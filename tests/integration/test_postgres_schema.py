"""Real PostgreSQL schema checks, using standalone mode when sockets are unavailable.

These exercise SQL migrations, RLS and constraints. They do not replace pgx
integration, failover or concurrent-session tests against a running server.
"""
import os
import json
import hashlib
from datetime import datetime, timedelta, timezone
import re
from pathlib import Path
import subprocess
import tempfile
import unittest

ROOT = Path(__file__).resolve().parents[2]
PG_BIN = Path(os.environ.get("NOC_PG_BIN", "/usr/lib/postgresql/17/bin"))
CURRENT_SCHEMA = int(re.search(r"const Current = (\d+)", (ROOT / "backend/internal/dbschema/schema.go").read_text()).group(1))


def recovery_sql(name):
    source = (ROOT / "backend/internal/recovery/database.go").read_text()
    match = re.search(r"const " + re.escape(name) + r"\s*=\s*`([\s\S]*?)`", source)
    if not match:
        raise AssertionError("recovery SQL constant missing: " + name)
    return match.group(1)


def recovery_review_sql(name):
    source = (ROOT / "backend/internal/platform/recovery_review.go").read_text()
    match = re.search(r"const " + re.escape(name) + r"\s*=\s*`([\s\S]*?)`", source)
    if not match:
        raise AssertionError("recovery review SQL constant missing: " + name)
    return match.group(1)


def original_rows_sql(name):
    source = (ROOT / "backend/internal/recovery/original_rows.go").read_text()
    match = re.search(r"const " + re.escape(name) + r"\s*=\s*`([\s\S]*?)`", source)
    if not match:
        raise AssertionError("original-row SQL constant missing: " + name)
    return match.group(1)


@unittest.skipUnless((PG_BIN / "postgres").exists() and os.geteuid() != 0,
                     "PostgreSQL 17 binaries and a non-root user are required")
class PostgreSQLSchema(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.temp = tempfile.TemporaryDirectory(prefix="noc-schema-")
        cls.data = Path(cls.temp.name) / "data"
        init = subprocess.run([str(PG_BIN / "initdb"), "-D", str(cls.data),
                               "--no-locale", "--encoding=UTF8", "--auth=reject"],
                              capture_output=True, text=True, timeout=30)
        if init.returncode:
            raise RuntimeError(init.stderr)
        migrations = sorted((ROOT / "backend/db/migrations").glob("*.sql"))
        cls.sql("\n".join(path.read_text() for path in migrations))
        cls.sql("""
CREATE ROLE noc_schema_runtime NOSUPERUSER NOBYPASSRLS;
INSERT INTO workspaces(id,name) VALUES
 ('10000000-0000-4000-8000-000000000001','Core'),
 ('10000000-0000-4000-8000-000000000002','Other');
INSERT INTO connectors(workspace_id,id,data,version) VALUES
 ('10000000-0000-4000-8000-000000000001','30000000-0000-4000-8000-000000000001','{"name":"Core source"}',1),
 ('10000000-0000-4000-8000-000000000002','30000000-0000-4000-8000-000000000002','{"name":"Other source"}',1);
INSERT INTO audit_records(workspace_id,id,actor,action,resource_id) VALUES
 ('10000000-0000-4000-8000-000000000001','40000000-0000-4000-8000-000000000001','test','verify','schema');
""")
        cls.sql((ROOT / "backend/db/runtime_grants.sql").read_text().replace(
            "NOC_RUNTIME_ROLE", "noc_schema_runtime"))

    @classmethod
    def tearDownClass(cls):
        cls.temp.cleanup()

    @classmethod
    def sql(cls, statement):
        result = subprocess.run([str(PG_BIN / "postgres"), "--single", "-j",
                                 "-D", str(cls.data), "postgres"],
                                input=statement + "\n\n", text=True,
                                capture_output=True, timeout=30)
        # PostgreSQL standalone may exit zero after a failed statement.
        if result.returncode or "ERROR:" in result.stderr or "FATAL:" in result.stderr:
            raise AssertionError(result.stderr + result.stdout)
        return result.stdout

    def test_monitoring_loop_declared_runtime_profile_matches_real_database_and_grants(self):
        source=(ROOT/'backend/internal/platform/monitoring_loop_live_test.go').read_text()
        query=re.search(r'const monitoringLoopRuntimeProfileSQL = "([^"\n]+)"',source).group(1)
        self.sql(f"""
BEGIN;
SET LOCAL ROLE noc_schema_runtime;
CREATE TEMP VIEW monitoring_runtime_profile(server_version_num,schema_version) AS {query};
DO $test$ DECLARE r record; super boolean;bypass boolean;owns boolean; BEGIN
 SELECT * INTO r FROM monitoring_runtime_profile;
 IF r.server_version_num<170000 OR r.server_version_num>=180000 OR r.schema_version<>{CURRENT_SCHEMA} THEN RAISE EXCEPTION 'declared component versions do not match';END IF;
 SELECT u.rolsuper,u.rolbypassrls,d.datdba=u.oid INTO super,bypass,owns FROM pg_roles u JOIN pg_database d ON d.datname=current_database() WHERE u.rolname=current_user;
 IF super OR bypass OR owns THEN RAISE EXCEPTION 'runtime is privileged or owns database';END IF;
END $test$;
ROLLBACK;
""")

    def test_log_admission_scope_migration_preserves_metric_budgets_and_recovery_guards(self):
        migration = (ROOT / "backend/db/migrations/026_log_admission_scopes.sql").read_text()
        # Exercise the actual 025 -> 026 upgrade in its own disposable cluster.
        # A later migration intentionally prevents replaying 026 over its newer
        # recovery guard. Standalone mode does not qualify live RLS enforcement.
        with tempfile.TemporaryDirectory(prefix="noc-log-scope-upgrade-") as directory:
            data = Path(directory) / "data"
            init = subprocess.run([str(PG_BIN / "initdb"), "-D", str(data),
                                   "--no-locale", "--encoding=UTF8", "--auth=reject"],
                                  capture_output=True, text=True, timeout=30)
            self.assertEqual(init.returncode, 0, init.stderr)
            prior = "\n".join(path.read_text() for path in sorted((ROOT / "backend/db/migrations").glob("*.sql"))
                              if int(path.name.split("_", 1)[0]) <= 25)
            fixture = """
CREATE ROLE noc_schema_runtime NOSUPERUSER NOBYPASSRLS;
INSERT INTO workspaces(id,name) VALUES('10000000-0000-4000-8000-000000000001','Quota upgrade fixture');
GRANT SELECT,INSERT,UPDATE ON telemetry_admission_buckets TO noc_schema_runtime;
"""
            result = subprocess.run([str(PG_BIN / "postgres"), "--single", "-j", "-D", str(data), "postgres"],
                                    input=prior + "\n\n" + fixture + "\n\n", text=True, capture_output=True, timeout=30)
            self.assertEqual(result.returncode, 0, result.stderr)
            self.assertNotIn("ERROR:", result.stderr)
            self.assertNotIn("FATAL:", result.stderr)
            self._log_scope_upgrade_assertions(data, migration)

    def _log_scope_upgrade_assertions(self, data, migration):
        statement = f"""
BEGIN;
INSERT INTO telemetry_admission_buckets VALUES
 ('10000000-0000-4000-8000-000000000001','workspace',repeat('a',64),1234567,7654321,'2026-11-14T12:00:00Z'),
 ('10000000-0000-4000-8000-000000000001','collector:30000000-0000-4000-8000-000000000001',repeat('a',64),2345678,8765432,'2026-11-14T12:00:00Z');
CREATE TEMP TABLE original_metric_budgets AS SELECT * FROM telemetry_admission_buckets;
{migration}
{migration}
DO $test$ DECLARE definition text; name text; BEGIN
 IF EXISTS(SELECT * FROM original_metric_budgets EXCEPT SELECT * FROM telemetry_admission_buckets)
  OR EXISTS(SELECT * FROM telemetry_admission_buckets EXCEPT SELECT * FROM original_metric_budgets)
 THEN RAISE EXCEPTION 'migration changed existing budgets';END IF;
 FOREACH name IN ARRAY ARRAY['quarantine_installation(uuid,uuid,text,text)','apply_recovery_evidence(uuid,uuid,text,text)'] LOOP
  definition:=pg_get_functiondef(name::regprocedure);
  IF position('generate_series(1,26)' IN definition)=0 OR position('generate_series(1,25)' IN definition)>0
   THEN RAISE EXCEPTION 'recovery guard was not advanced';END IF;
 END LOOP;
END $test$;
SELECT set_config('app.workspace_id','10000000-0000-4000-8000-000000000001',true);
SET LOCAL ROLE noc_schema_runtime;
INSERT INTO telemetry_admission_buckets VALUES
 ('10000000-0000-4000-8000-000000000001','logs:workspace',repeat('b',64),1000000,2000000,clock_timestamp()),
 ('10000000-0000-4000-8000-000000000001','logs:source:30000000-0000-4000-8000-000000000001',repeat('b',64),1000000,2000000,clock_timestamp());
DO $test$ DECLARE bad text; BEGIN
 FOREACH bad IN ARRAY ARRAY['logs:source:','logs:source:not-an-id','logs:workspace:extra','logs:collector:30000000-0000-4000-8000-000000000001','logs:source:30000000-0000-4000-8000-000000000001extra'] LOOP
  BEGIN
   INSERT INTO telemetry_admission_buckets VALUES('10000000-0000-4000-8000-000000000001',bad,repeat('b',64),1000000,2000000,clock_timestamp());
   RAISE EXCEPTION 'invalid scope accepted';
  EXCEPTION WHEN check_violation THEN NULL;END;
 END LOOP;
 BEGIN DELETE FROM telemetry_admission_buckets WHERE scope_key='logs:workspace';RAISE EXCEPTION 'runtime may delete budgets';EXCEPTION WHEN insufficient_privilege THEN NULL;END;
 IF EXISTS(SELECT 1 FROM pg_class WHERE relname='telemetry_admission_buckets' AND (NOT relrowsecurity OR NOT relforcerowsecurity))
  THEN RAISE EXCEPTION 'quota RLS weakened';END IF;
END $test$;
ROLLBACK;
"""
        result = subprocess.run([str(PG_BIN / "postgres"), "--single", "-j", "-D", str(data), "postgres"],
                                input=statement + "\n\n", text=True, capture_output=True, timeout=30)
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertNotIn("ERROR:", result.stderr)
        self.assertNotIn("FATAL:", result.stderr)

    def test_telemetry_admission_real_aggregate_null_expiry_scope_and_invalid_clocks(self):
        source=(ROOT/'backend/internal/platform/telemetry_capacity.go').read_text()
        query=re.search(r"const telemetrySeriesStatsSQL = `([\s\S]*?)`",source).group(1)
        query=query.replace('$1',"'10000000-0000-4000-8000-000000000001'::uuid").replace('$2',"'30000000-0000-4000-8000-000000000001'::uuid").replace('$3',"'2026-11-12T10:00:00Z'::timestamptz")
        # Real production aggregate, including nullable min clocks; standalone
        # scope comes from explicit predicates, not qualified live RLS filtering.
        self.sql(f"""
BEGIN;
CREATE TEMP VIEW admission_stats(ws_count,own_count,ws_earliest,own_earliest,invalid_count,ws_retained,own_retained) AS {query};
DO $test$ DECLARE r record; BEGIN
 SELECT * INTO r FROM admission_stats;
 IF r.ws_count<>0 OR r.own_count<>0 OR r.ws_earliest IS NOT NULL OR r.own_earliest IS NOT NULL OR r.invalid_count<>0 THEN RAISE EXCEPTION 'empty registry fabricated clock/count';END IF;
END $test$;
ROLLBACK;
""")
        self.sql(f"""
BEGIN;
INSERT INTO connectors(workspace_id,id,data,version) VALUES('10000000-0000-4000-8000-000000000001','30000000-0000-4000-8000-000000000061','{{}}',1);
INSERT INTO telemetry_series_registry VALUES
 ('10000000-0000-4000-8000-000000000001','30000000-0000-4000-8000-000000000001',repeat('a',64),'2026-11-13T09:00:00Z'),
 ('10000000-0000-4000-8000-000000000001','30000000-0000-4000-8000-000000000061',repeat('b',64),'2026-11-12T11:00:00Z'),
 ('10000000-0000-4000-8000-000000000001','30000000-0000-4000-8000-000000000001',repeat('c',64),'2026-11-12T10:00:00Z'),
 ('10000000-0000-4000-8000-000000000002','30000000-0000-4000-8000-000000000002',repeat('d',64),'2026-11-13T10:00:00Z');
CREATE TEMP VIEW admission_stats(ws_count,own_count,ws_earliest,own_earliest,invalid_count,ws_retained,own_retained) AS {query};
DO $test$ DECLARE r record; BEGIN
 SELECT * INTO r FROM admission_stats;
 IF r.ws_count<>2 OR r.own_count<>1 OR r.ws_retained<>3 OR r.own_retained<>2 OR r.ws_earliest<>'2026-11-12T11:00:00Z'::timestamptz OR r.own_earliest<>'2026-11-13T09:00:00Z'::timestamptz OR r.invalid_count<>0 THEN RAISE EXCEPTION 'scope or exact expiry wrong';END IF;
 UPDATE telemetry_series_registry SET last_attempt_at='infinity' WHERE series_hash=repeat('a',64);
 SELECT * INTO r FROM admission_stats;
 IF r.invalid_count<>1 THEN RAISE EXCEPTION 'infinite retained clock hidden';END IF;
 UPDATE telemetry_series_registry SET last_attempt_at='0001-01-01T00:00:00Z' WHERE series_hash=repeat('a',64);
 SELECT * INTO r FROM admission_stats;
 IF r.invalid_count<>1 THEN RAISE EXCEPTION 'expired invalid clock hidden';END IF;
END $test$;
ROLLBACK;
""")

    def test_telemetry_admission_constraints_grants_atomic_rollback_and_recovery_schema(self):
        self.sql(f"""
BEGIN;
SELECT set_config('app.workspace_id','10000000-0000-4000-8000-000000000001',true);
SET LOCAL ROLE noc_schema_runtime;
INSERT INTO telemetry_admission_buckets VALUES('10000000-0000-4000-8000-000000000001','workspace',repeat('a',64),2000000,1000000,clock_timestamp());
DO $test$ BEGIN
 BEGIN DELETE FROM telemetry_admission_buckets;RAISE EXCEPTION 'runtime may reset budgets';EXCEPTION WHEN insufficient_privilege THEN NULL;END;
 BEGIN UPDATE telemetry_admission_buckets SET sample_tokens=-1;RAISE EXCEPTION 'negative credit accepted';EXCEPTION WHEN check_violation THEN NULL;END;
 BEGIN
  UPDATE telemetry_admission_buckets SET sample_tokens=0;
  INSERT INTO telemetry_series_registry VALUES('10000000-0000-4000-8000-000000000001','30000000-0000-4000-8000-000000000002',repeat('b',64),clock_timestamp());
  RAISE EXCEPTION 'foreign collector accepted';
 EXCEPTION WHEN foreign_key_violation THEN NULL;END;
 IF (SELECT sample_tokens FROM telemetry_admission_buckets)<>2000000 THEN RAISE EXCEPTION 'late registry failure did not roll back debit';END IF;
 BEGIN INSERT INTO telemetry_series_registry VALUES('10000000-0000-4000-8000-000000000001','30000000-0000-4000-8000-000000000001','bad',clock_timestamp());RAISE EXCEPTION 'invalid hash accepted';EXCEPTION WHEN check_violation THEN NULL;END;
 IF EXISTS(SELECT 1 FROM pg_class WHERE relname IN ('telemetry_admission_buckets','telemetry_series_registry') AND (NOT relrowsecurity OR NOT relforcerowsecurity)) THEN RAISE EXCEPTION 'quota tables lack forced RLS';END IF;
END $test$;
RESET ROLE;
DO $test$ DECLARE f text; BEGIN
 IF (SELECT max(version) FROM schema_migrations)<>{CURRENT_SCHEMA} THEN RAISE EXCEPTION 'schema mismatch';END IF;
 f:=pg_get_functiondef('apply_recovery_evidence(uuid,uuid,text,text)'::regprocedure);
 IF position('max(version) FROM public.schema_migrations)<>{CURRENT_SCHEMA}' IN f)=0 THEN RAISE EXCEPTION 'recovery schema gate not bridged';END IF;
END $test$;
ROLLBACK;
""")

    def test_response_member_lock_is_scoped_and_preserves_read_only_identity_grants(self):
        self.sql("""
BEGIN;
INSERT INTO users(id,issuer,subject,username,name) VALUES('23000000-0000-4000-8000-000000000051','local','triage-51','triage-51','Triage member');
INSERT INTO memberships(user_id,workspace_id,role,sites) VALUES('23000000-0000-4000-8000-000000000051','10000000-0000-4000-8000-000000000001','operator','["Tripoli DC"]');
SELECT set_config('app.workspace_id','10000000-0000-4000-8000-000000000001',true);
SET LOCAL ROLE noc_schema_runtime;
DO $test$ DECLARE m jsonb; BEGIN
 m:=lock_response_member('10000000-0000-4000-8000-000000000001','23000000-0000-4000-8000-000000000051');
 IF m->>'role'<>'operator' OR m->'sites'<>'["Tripoli DC"]'::jsonb THEN RAISE EXCEPTION 'current member metadata not locked';END IF;
 IF lock_response_member('10000000-0000-4000-8000-000000000002','23000000-0000-4000-8000-000000000051') IS NOT NULL THEN RAISE EXCEPTION 'foreign context accepted';END IF;
 IF lock_response_member('10000000-0000-4000-8000-000000000001',gen_random_uuid()) IS NOT NULL THEN RAISE EXCEPTION 'unknown member accepted';END IF;
 BEGIN PERFORM role FROM memberships FOR SHARE;RAISE EXCEPTION 'runtime granted identity update/lock rights';EXCEPTION WHEN insufficient_privilege THEN NULL;END;
 BEGIN UPDATE memberships SET role='admin';RAISE EXCEPTION 'runtime granted membership edits';EXCEPTION WHEN insufficient_privilege THEN NULL;END;
 IF EXISTS(SELECT 1 FROM pg_proc p CROSS JOIN LATERAL aclexplode(p.proacl) a WHERE p.oid='lock_response_member(uuid,uuid)'::regprocedure AND a.grantee=0 AND a.privilege_type='EXECUTE') THEN RAISE EXCEPTION 'public may invoke response authority';END IF;
END $test$;
RESET ROLE;
UPDATE memberships SET active=false WHERE user_id='23000000-0000-4000-8000-000000000051';
SET LOCAL ROLE noc_schema_runtime;
DO $test$ BEGIN IF lock_response_member('10000000-0000-4000-8000-000000000001','23000000-0000-4000-8000-000000000051') IS NOT NULL THEN RAISE EXCEPTION 'revoked membership accepted';END IF;END $test$;
RESET ROLE;
UPDATE memberships SET active=true WHERE user_id='23000000-0000-4000-8000-000000000051';
UPDATE users SET active=false WHERE id='23000000-0000-4000-8000-000000000051';
SET LOCAL ROLE noc_schema_runtime;
DO $test$ BEGIN IF lock_response_member('10000000-0000-4000-8000-000000000001','23000000-0000-4000-8000-000000000051') IS NOT NULL THEN RAISE EXCEPTION 'disabled user accepted';END IF;END $test$;
ROLLBACK;
""")

    @unittest.skip("Standalone PostgreSQL bypasses row filtering; run test_postgres_live with a server")
    def test_rls_default_deny_and_workspace_scope_survive_reopen(self):
        self.sql("""
SET ROLE noc_schema_runtime;
DO $test$ BEGIN
 IF (SELECT count(*) FROM connectors) <> 0 THEN RAISE EXCEPTION 'RLS default deny failed'; END IF;
END $test$;
BEGIN;
SELECT set_config('app.workspace_id','10000000-0000-4000-8000-000000000001',true);
DO $test$ BEGIN
 IF (SELECT count(*) FROM connectors) <> 1 THEN RAISE EXCEPTION 'workspace read leaked'; END IF;
 IF EXISTS(SELECT 1 FROM connectors WHERE data->>'name'='Other source') THEN RAISE EXCEPTION 'foreign row visible'; END IF;
 BEGIN
  INSERT INTO connectors(workspace_id,id,data,version) VALUES
   ('10000000-0000-4000-8000-000000000002','30000000-0000-4000-8000-000000000099','{}',1);
  RAISE EXCEPTION 'foreign write succeeded';
 EXCEPTION WHEN insufficient_privilege THEN NULL;
 END;
END $test$;
COMMIT;
DO $test$ BEGIN
 IF (SELECT count(*) FROM connectors) <> 0 THEN RAISE EXCEPTION 'transaction scope persisted'; END IF;
END $test$;
""")

    def test_sentinel_certificate_upgrade_from027_preserves_existing_identity_and_receipt(self):
        # A distinct prior-schema database exercises backfill, not a downgrade
        # of the current schema or a fixture-only migration string assertion.
        with tempfile.TemporaryDirectory(prefix="noc-sentinel-upgrade-") as directory:
            data = Path(directory) / "data"
            result = subprocess.run([str(PG_BIN / "initdb"), "-D", str(data),
                "--no-locale", "--encoding=UTF8", "--auth=reject"], capture_output=True, text=True, timeout=30)
            self.assertEqual(result.returncode, 0, result.stderr)
            previous = type(self).data
            type(self).data = data
            try:
                self.sql("\n".join(p.read_text() for p in sorted((ROOT / "backend/db/migrations").glob("*.sql")) if int(p.name[:3]) <= 27))
                ws = "10000000-0000-4000-8000-000000000001"
                agent = "20000000-0000-4000-8000-000000000001"
                source = "30000000-0000-4000-8000-000000000001"
                asset = "40000000-0000-4000-8000-000000000001"
                author = "50000000-0000-4000-8000-000000000001"
                enrollment = "60000000-0000-4000-8000-000000000001"
                event = "70000000-0000-4000-8000-000000000001"
                producer = "80000000-0000-4000-8000-000000000001"
                at = "2026-11-14T12:00:00Z"
                common = dict(workspace_id=ws, version=1, site="Explicit upgrade fixture", created_at=at)
                rows = {
                    "connectors": dict(common, id=source, name="Native fixture", kind="native_sentinel", state="active", asset_id=asset, sentinel_agent_id=agent),
                    "assets": dict(common, id=asset, name="Existing fixture", connector_id=source, source_id="fixture:upgrade", type="server", state="unknown"),
                    "sentinel_enrollments": dict(common, id=enrollment, asset_id=asset, hostname="upgrade-fixture", proposed_by=author, configuration_yaml="schema_version: 1\nrevision: 1\nsystem: {enabled: true}\n", config_revision="1", config_sha256="a"*64, state="proposed"),
                    "sentinel_agents": dict(common, id=agent, asset_id=asset, source_id=source, hostname="upgrade-fixture", enrollment_id=enrollment, state="active", source_state="active", certificate_sha256="b"*64, certificate_not_before="2026-11-14T11:59:00Z", certificate_expires_at="2026-12-14T11:59:00Z", _certificate_pem="Explicit SQL schema fixture, not a usable credential", _csr_sha256="c"*64, desired_config_revision="1", desired_config_sha256="a"*64, applied_config_revision="", applied_config_sha256="", producer_id=producer),
                    "sentinel_samples": dict(common, id=event, receipt_id=event, agent_id=agent, asset_id=asset, source_id=source, producer_id=producer, sequence="9007199254740993", certificate_sha256="b"*64, config_revision="1", config_sha256="a"*64, collector="system", sha256="d"*64, journal_key="e"*64, received_at=at, observed_at=at, measurements=1, state="accepted", projection_offset=0, projection_attempts=0, generation=0),
                }
                seed = f"BEGIN; INSERT INTO workspaces(id,name) VALUES('{ws}','Upgrade fixture'); SELECT set_config('app.workspace_id','{ws}',true); INSERT INTO users(id,username,name,issuer,subject) VALUES('{author}','fixture','Fixture','local','fixture'); INSERT INTO memberships(workspace_id,user_id,role) VALUES('{ws}','{author}','engineer');"
                for table, row in rows.items():
                    seed += f"INSERT INTO {table}(workspace_id,id,data,version) VALUES('{ws}','{row['id']}','{json.dumps(row)}'::jsonb,1);"
                seed += "CREATE TABLE upgrade_agent_original AS SELECT data FROM sentinel_agents; CREATE TABLE upgrade_sample_original AS SELECT data FROM sentinel_samples; COMMIT;"
                self.sql(seed)
                migration = (ROOT / "backend/db/migrations/028_sentinel_certificates.sql").read_text()
                self.sql(migration)
                self.sql(migration)
                self.sql(f"""
BEGIN;SELECT set_config('app.workspace_id','{ws}',true);
DO $test$ DECLARE a jsonb; h jsonb; f text; BEGIN
 SELECT data INTO a FROM sentinel_agents WHERE id='{agent}';
 IF a-'certificate_generation' IS DISTINCT FROM (SELECT data FROM upgrade_agent_original) OR a->>'certificate_generation'<>'1' THEN RAISE EXCEPTION 'upgrade rewrote existing identity'; END IF;
 IF (SELECT data FROM sentinel_samples) IS DISTINCT FROM (SELECT data FROM upgrade_sample_original) THEN RAISE EXCEPTION 'upgrade rewrote retained receipt'; END IF;
 SELECT data INTO h FROM sentinel_certificates WHERE agent_id='{agent}';
 IF h->>'certificate_sha256'<>a->>'certificate_sha256' OR h->>'_certificate_pem'<>a->>'_certificate_pem' OR h->>'activated_at'<>a->>'created_at' OR (SELECT count(*) FROM sentinel_certificates)<>1 THEN RAISE EXCEPTION 'upgrade history is not exact/idempotent'; END IF;
 f:=pg_get_functiondef('quarantine_installation(uuid,uuid,text,text)'::regprocedure);
 IF position('generate_series(1,28)' IN f)=0 OR (SELECT max(version) FROM schema_migrations)<>28 OR (SELECT count(*) FROM schema_migrations)<>28 THEN RAISE EXCEPTION 'upgrade recovery ledger differs'; END IF;
END $test$;COMMIT;
""")
            finally:
                type(self).data = previous

    def test_composite_foreign_key_blocks_cross_workspace_asset(self):
        self.sql("""
SET ROLE noc_schema_runtime;
BEGIN;
SELECT set_config('app.workspace_id','10000000-0000-4000-8000-000000000001',true);
DO $test$ BEGIN
 BEGIN
  INSERT INTO assets(workspace_id,id,data,version) VALUES
   ('10000000-0000-4000-8000-000000000001','50000000-0000-4000-8000-000000000001',
    '{"source_id":"host1","connector_id":"30000000-0000-4000-8000-000000000002"}',1);
  RAISE EXCEPTION 'cross-workspace relation accepted';
 EXCEPTION WHEN foreign_key_violation THEN NULL;
 END;
END $test$;
COMMIT;
""")

    def test_runtime_audit_is_append_only(self):
        self.sql("""
SET ROLE noc_schema_runtime;
BEGIN;
SELECT set_config('app.workspace_id','10000000-0000-4000-8000-000000000001',true);
DO $test$ BEGIN
 BEGIN UPDATE audit_records SET actor='modified'; RAISE EXCEPTION 'audit update accepted';
 EXCEPTION WHEN insufficient_privilege THEN NULL; END;
 BEGIN DELETE FROM audit_records; RAISE EXCEPTION 'audit deletion accepted';
 EXCEPTION WHEN insufficient_privilege THEN NULL; END;
 IF (SELECT count(*) FROM audit_records) <> 1 THEN RAISE EXCEPTION 'audit lost'; END IF;
END $test$;
COMMIT;
""")

    def test_migration_is_repeatable(self):
        self.sql("\n".join(p.read_text() for p in sorted(
            (ROOT / "backend/db/migrations").glob("*.sql"))))

    def test_recovery_complete_schema_fingerprint_binds_semantics(self):
        schema = recovery_sql("SchemaSQL")
        # Real PostgreSQL executes the exact query consumed by pgx. Each change
        # must alter the schema evidence; rollback leaves other fixtures intact.
        changes = [
            "ALTER TABLE recovery_fingerprint_probe ADD COLUMN changed text",
            "ALTER TABLE recovery_fingerprint_probe ALTER COLUMN label SET DEFAULT 'default'",
            "ALTER TABLE recovery_fingerprint_probe ALTER COLUMN label TYPE text COLLATE \"C\"",
            "ALTER TABLE recovery_fingerprint_probe ENABLE ROW LEVEL SECURITY",
            "ALTER TABLE recovery_fingerprint_probe FORCE ROW LEVEL SECURITY",
            "CREATE POLICY recovery_probe ON recovery_fingerprint_probe USING(true)",
            "ALTER POLICY recovery_probe ON recovery_fingerprint_probe TO noc_schema_runtime",
            "ALTER TABLE recovery_fingerprint_probe DISABLE TRIGGER recovery_probe_trigger",
            "CREATE INDEX recovery_probe_index ON recovery_fingerprint_probe(label)",
            "ALTER TABLE recovery_fingerprint_probe SET (fillfactor=80)",
            "ALTER VIEW recovery_probe_view SET (security_invoker=true)",
            "CREATE TYPE recovery_probe_enum AS ENUM ('one','two')",
            "CREATE DOMAIN recovery_probe_domain AS text CHECK(length(VALUE)>2)",
            "ALTER DOMAIN recovery_probe_domain SET NOT NULL",
            "CREATE FUNCTION recovery_probe_function() RETURNS int LANGUAGE sql AS 'SELECT 42'",
        ]
        checks = []
        for change in changes:
            checks.append(f"before_value := ({schema}); {change}; after_value := ({schema}); "
                          "IF before_value=after_value THEN RAISE EXCEPTION 'schema semantic change missed'; END IF;")
        self.sql("BEGIN;\n" + """
CREATE TABLE recovery_fingerprint_probe(id uuid PRIMARY KEY,label text);
CREATE FUNCTION recovery_probe_trigger_fn() RETURNS trigger LANGUAGE plpgsql AS
 'BEGIN RETURN NEW; END';
CREATE TRIGGER recovery_probe_trigger BEFORE INSERT ON recovery_fingerprint_probe
 FOR EACH ROW EXECUTE FUNCTION recovery_probe_trigger_fn();
CREATE VIEW recovery_probe_view AS SELECT id FROM recovery_fingerprint_probe;
DO $test$ DECLARE before_value text; after_value text; BEGIN
""" + "\n".join(checks) + "\nEND $test$;\nROLLBACK;")

    def test_recovery_fingerprint_rejects_unsupported_application_objects(self):
        unsupported = recovery_sql("UnsupportedSQL")
        probes = [
            "CREATE SEQUENCE recovery_probe_sequence",
            "CREATE TABLE recovery_probe_partitioned(id int) PARTITION BY RANGE(id)",
            "CREATE MATERIALIZED VIEW recovery_probe_materialized AS SELECT 1 AS id",
            "CREATE TYPE recovery_probe_composite AS (id int)",
            "CREATE SCHEMA recovery_probe_extra; CREATE FUNCTION recovery_probe_extra.only_function() RETURNS int LANGUAGE sql AS 'SELECT 1'",
            "SELECT lo_create(0)",
            "CREATE COLLATION recovery_probe_collation FROM \"C\"",
            "CREATE TABLE recovery_probe_parent(id int); CREATE TABLE recovery_probe_child() INHERITS(recovery_probe_parent)",
        ]
        for probe in probes:
            with self.subTest(probe=probe):
                self.sql(f"""BEGIN;
DO $test$ BEGIN IF ({unsupported}) THEN RAISE EXCEPTION 'baseline unexpectedly unsupported'; END IF; END $test$;
{probe};
DO $test$ BEGIN IF NOT ({unsupported}) THEN RAISE EXCEPTION 'unsupported object was silently omitted'; END IF; END $test$;
ROLLBACK;
""")

    def test_recovery_snapshot_json_normalizes_clocks_bytes_and_row_order(self):
        normalize = recovery_sql("NormalizeSQL")
        self.sql("""BEGIN;
CREATE TABLE recovery_row_probe(id int,at timestamptz,body bytea,measure double precision);
INSERT INTO recovery_row_probe VALUES(2,'2026-11-03T10:11:12Z','\\x00ff',1.234567890123456),
 (1,'2026-11-03T10:11:12Z','\\x0011',-0.0);
SET TimeZone='Africa/Tripoli'; SET DateStyle='SQL, DMY'; SET bytea_output='escape';
""" + normalize + ";\n" + """
DO $test$ DECLARE rows text[]; BEGIN
 SELECT array_agg(body ORDER BY body COLLATE "C") INTO rows FROM
  (SELECT to_jsonb(t)::text AS body FROM recovery_row_probe t) x;
 IF rows[1] NOT LIKE '%"id": 1%' OR rows[2] NOT LIKE '%"id": 2%'
  OR rows[1] NOT LIKE '%2026-11-03T10:11:12+00:00%'
  OR rows[1] NOT LIKE '%0011%' THEN RAISE EXCEPTION 'canonical row settings/order failed'; END IF;
END $test$; ROLLBACK;
""")

    def test_original_row_transformations_match_actual_quarantine_and_preserve_raw_fields(self):
        # Real SQL quarantine with a non-UTC session; expectations use original
        # raw snapshots and the physical gate's exact emitted timestamp text.
        setup = """
BEGIN;
SET LOCAL TimeZone='Africa/Tripoli';
SELECT set_config('app.workspace_id','10000000-0000-4000-8000-000000000001',true);
INSERT INTO users(id,username,name,issuer,subject,active) VALUES
 ('85000000-0000-4000-8000-000000000001','rows-active','Rows active','local','rows-active',true),
 ('85000000-0000-4000-8000-000000000002','rows-disabled','Rows disabled','local','rows-disabled',false);
INSERT INTO memberships(user_id,workspace_id,role,sites) VALUES
 ('85000000-0000-4000-8000-000000000001','10000000-0000-4000-8000-000000000001','admin','["85000000-0000-4000-8000-000000000009","85000000-0000-4000-8000-000000000008"]'),
 ('85000000-0000-4000-8000-000000000002','10000000-0000-4000-8000-000000000001','viewer','[]');
INSERT INTO connector_credentials(connector_id,workspace_id,token_hash,active) VALUES
 ('30000000-0000-4000-8000-000000000001','10000000-0000-4000-8000-000000000001','original-retained-token-hash',true);
INSERT INTO event_receipts(workspace_id,id,connector_id,source_event_id,payload_hash,event,status) VALUES
 ('10000000-0000-4000-8000-000000000001','85000000-0000-4000-8000-000000000003','30000000-0000-4000-8000-000000000001','original-row-receipt','fixture','{}','accepted');
INSERT INTO jobs(workspace_id,id,receipt_id,state,owner,generation,attempts,due_at) VALUES
 ('10000000-0000-4000-8000-000000000001','85000000-0000-4000-8000-000000000004','85000000-0000-4000-8000-000000000003','processing','original-worker',4,2,'2026-10-30 03:00:00+00'),
 ('10000000-0000-4000-8000-000000000001','85000000-0000-4000-8000-000000000005','85000000-0000-4000-8000-000000000003','done','retained-done-owner',7,3,'2026-10-30 02:00:00+00');
INSERT INTO notifications(workspace_id,id,data,version) VALUES
 ('10000000-0000-4000-8000-000000000001','85000000-0000-4000-8000-000000000006','{"root_id":"85000000-0000-4000-8000-000000000006","stage":0,"state":"pending","generation":4,"version":1,"recipient":"local fixture","original_evidence":{"retained":"complete raw context"}}',1),
 ('10000000-0000-4000-8000-000000000001','85000000-0000-4000-8000-000000000007','{"root_id":"85000000-0000-4000-8000-000000000007","stage":0,"state":"delivered","generation":7,"version":1,"updated_at":"2026-10-30T01:00:00+02:00","recovery_cancelled":true}',1);
"""
        tables = ["workspaces", "connector_credentials", "memberships", "users", "jobs", "notifications", "installation_recovery"]
        setup += "\n".join(f"CREATE TEMP TABLE original_{t} AS SELECT * FROM public.{t};" for t in tables)
        setup += """
SELECT quarantine_installation((SELECT id FROM installation_identity WHERE singleton),'10000000-0000-4000-8000-000000000001',repeat('a',64),'Original-row SQL fixture');
-- These are the physical SQL updates made by restrictive access reconciliation.
UPDATE memberships m SET active=false FROM users u WHERE u.id=m.user_id AND NOT u.active;
UPDATE memberships SET sites=(SELECT coalesce(jsonb_agg(value ORDER BY value::text COLLATE "C"),'[]'::jsonb) FROM jsonb_array_elements(sites)) WHERE active;
SET LOCAL TimeZone='UTC';
"""
        expressions = {
            "workspaces": "ExpectedWorkspacesSQL", "connector_credentials": "ExpectedCredentialsSQL",
            "memberships": "ExpectedMembershipsSQL", "jobs": "ExpectedJobsSQL",
            "notifications": "ExpectedNotificationsSQL", "installation_recovery": "ExpectedGateSQL",
        }
        statements = [setup]
        for table, constant in expressions.items():
            query = original_rows_sql(constant)
            for t in tables:
                query = query.replace("public."+t+" ", "original_"+t+" ")
            if table == "installation_recovery":
                fields = ["recovery_id", "installation_id", "workspace_id", "checkpoint_hash", "reason", "started_at", "receipt"]
                for n, field in reversed(list(enumerate(fields,1))):
                    query = query.replace(f"${n}", f"(SELECT {field} FROM installation_recovery WHERE singleton)")
            else:
                field = "receipt" if table == "notifications" else "started_at"
                query = query.replace("$1", f"(SELECT {field} FROM installation_recovery WHERE singleton)")
            statements.append(f"CREATE TEMP TABLE expected_{table}(raw) AS {query};")
            statements.append(f"""DO $test$ BEGIN
 IF (SELECT jsonb_agg(raw ORDER BY raw COLLATE "C") FROM expected_{table}) IS DISTINCT FROM
    (SELECT jsonb_agg(to_jsonb(t)::text ORDER BY to_jsonb(t)::text COLLATE "C") FROM public.{table} t)
 THEN RAISE EXCEPTION 'actual quarantine changed unexpected raw fields: {table}'; END IF;
END $test$;""")
        statements.append("""
UPDATE connector_credentials SET token_hash='altered retained hash';
UPDATE jobs SET attempts=attempts+1;
UPDATE notifications SET data=data||jsonb_build_object('original_evidence','altered raw context');
DO $test$ BEGIN
 IF (SELECT jsonb_agg(raw ORDER BY raw COLLATE "C") FROM expected_connector_credentials) =
    (SELECT jsonb_agg(to_jsonb(t)::text ORDER BY to_jsonb(t)::text COLLATE "C") FROM connector_credentials t) THEN RAISE EXCEPTION 'same count concealed credential rewrite'; END IF;
 IF (SELECT jsonb_agg(raw ORDER BY raw COLLATE "C") FROM expected_jobs) =
    (SELECT jsonb_agg(to_jsonb(t)::text ORDER BY to_jsonb(t)::text COLLATE "C") FROM jobs t) THEN RAISE EXCEPTION 'same count concealed job rewrite'; END IF;
 IF (SELECT jsonb_agg(raw ORDER BY raw COLLATE "C") FROM expected_notifications) =
    (SELECT jsonb_agg(to_jsonb(t)::text ORDER BY to_jsonb(t)::text COLLATE "C") FROM notifications t) THEN RAISE EXCEPTION 'same count concealed notification rewrite'; END IF;
END $test$; ROLLBACK;
""")
        self.sql("\n".join(statements))

    def test_original_retained_prefix_detects_same_count_rewrite_and_moved_clock(self):
        self.sql("""
BEGIN;
INSERT INTO audit_records(workspace_id,id,actor,action,resource_id,data,created_at) VALUES
 ('10000000-0000-4000-8000-000000000001','86000000-0000-4000-8000-000000000001','original actor','original evidence','original','{"private_context":"raw original"}','2026-10-29 01:00:00+00');
CREATE TEMP TABLE original_prefix AS SELECT * FROM audit_records;
CREATE TEMP TABLE prefix_cutoff AS SELECT max(created_at) AS through FROM audit_records;
INSERT INTO audit_records(workspace_id,id,actor,action,resource_id,created_at) VALUES
 ('10000000-0000-4000-8000-000000000001','86000000-0000-4000-8000-000000000002','new actor','recovery audit','new',(SELECT through+interval '1 second' FROM prefix_cutoff));
DO $test$ DECLARE original jsonb; actual jsonb; BEGIN
 SELECT jsonb_agg(to_jsonb(t)::text ORDER BY to_jsonb(t)::text COLLATE "C") INTO original FROM original_prefix t;
 SELECT jsonb_agg(to_jsonb(t)::text ORDER BY to_jsonb(t)::text COLLATE "C") INTO actual FROM audit_records t WHERE created_at<=(SELECT through FROM prefix_cutoff);
 IF original IS DISTINCT FROM actual THEN RAISE EXCEPTION 'valid later append failed original prefix'; END IF;
 UPDATE audit_records SET data='{"private_context":"changed with same ID/count"}' WHERE id='86000000-0000-4000-8000-000000000001';
 SELECT jsonb_agg(to_jsonb(t)::text ORDER BY to_jsonb(t)::text COLLATE "C") INTO actual FROM audit_records t WHERE created_at<=(SELECT through FROM prefix_cutoff);
 IF original=actual THEN RAISE EXCEPTION 'same count concealed original raw rewrite'; END IF;
 UPDATE audit_records SET data='{"private_context":"raw original"}',created_at=(SELECT through+interval '2 seconds' FROM prefix_cutoff) WHERE id='86000000-0000-4000-8000-000000000001';
 SELECT jsonb_agg(to_jsonb(t)::text ORDER BY to_jsonb(t)::text COLLATE "C") INTO actual FROM audit_records t WHERE created_at<=(SELECT through FROM prefix_cutoff);
 IF original=actual THEN RAISE EXCEPTION 'moving original clock concealed loss from prefix'; END IF;
END $test$; ROLLBACK;
""")

    def test_current_content_row_evidence_preserves_held_note_body_and_audience(self):
        # The complete snapshot stream uses to_jsonb(t)::text, not the positive
        # retention checkpoint projection. Keep the held ID unchanged while
        # altering raw content and prove the exact row evidence changes.
        self.sql("""
BEGIN;
SELECT set_config('app.workspace_id','10000000-0000-4000-8000-000000000001',true);
INSERT INTO incidents(workspace_id,id,data,version) VALUES('10000000-0000-4000-8000-000000000001','84000000-0000-4000-8000-000000000001','{"summary":"Held raw case","status":"in_progress","nested":{"local_reference":"RAW-20"}}',1);
INSERT INTO incident_updates(workspace_id,id,incident_id,author,audience,body) VALUES('10000000-0000-4000-8000-000000000001','84000000-0000-4000-8000-000000000002','84000000-0000-4000-8000-000000000001','Content owner','restricted','Original held private content');
INSERT INTO retention_holds(workspace_id,id,data,version) VALUES('10000000-0000-4000-8000-000000000001','84000000-0000-4000-8000-000000000003','{"id":"84000000-0000-4000-8000-000000000003","version":1,"state":"active","target_kind":"incident","target_id":"84000000-0000-4000-8000-000000000001","case_ref":"RAW-20","reason":"Preserve full raw case"}',1);
DO $test$ DECLARE original text;changed text;BEGIN
 SELECT to_jsonb(t)::text INTO original FROM incident_updates t WHERE id='84000000-0000-4000-8000-000000000002';
 IF original::jsonb->>'body'<>'Original held private content' OR original::jsonb->>'audience'<>'restricted' THEN RAISE EXCEPTION 'full row stream projected out private content/audience';END IF;
 UPDATE incident_updates SET body='Changed body with same held identity' WHERE id='84000000-0000-4000-8000-000000000002';
 SELECT to_jsonb(t)::text INTO changed FROM incident_updates t WHERE id='84000000-0000-4000-8000-000000000002';
 IF original=changed THEN RAISE EXCEPTION 'same ID hid changed held body';END IF;
 UPDATE incident_updates SET body='Original held private content',audience='operational' WHERE id='84000000-0000-4000-8000-000000000002';
 SELECT to_jsonb(t)::text INTO changed FROM incident_updates t WHERE id='84000000-0000-4000-8000-000000000002';
 IF original=changed THEN RAISE EXCEPTION 'same ID hid changed audience';END IF;
 IF NOT EXISTS(SELECT 1 FROM retention_holds WHERE id='84000000-0000-4000-8000-000000000003' AND target_id='84000000-0000-4000-8000-000000000001') THEN RAISE EXCEPTION 'content check lost actual hold';END IF;
END $test$;
ROLLBACK;
""")

    def test_oncall_membership_cannot_cross_workspace_and_responders_differ(self):
        self.sql("""
INSERT INTO users(id,issuer,subject,username,name) VALUES
 ('20000000-0000-4000-8000-000000000011','local','one','one','One'),
 ('20000000-0000-4000-8000-000000000012','local','two','two','Two');
INSERT INTO memberships(user_id,workspace_id,role,sites) VALUES
 ('20000000-0000-4000-8000-000000000011','10000000-0000-4000-8000-000000000001','operator','[]'),
 ('20000000-0000-4000-8000-000000000012','10000000-0000-4000-8000-000000000002','operator','[]');
DO $test$ BEGIN
 BEGIN
  INSERT INTO oncall_schedules(workspace_id,id,data,version) VALUES
   ('10000000-0000-4000-8000-000000000001','60000000-0000-4000-8000-000000000011',
    '{"primary_id":"20000000-0000-4000-8000-000000000011","secondary_id":"20000000-0000-4000-8000-000000000012"}',1);
  RAISE EXCEPTION 'foreign membership accepted';
 EXCEPTION WHEN foreign_key_violation THEN NULL; END;
 BEGIN
  INSERT INTO oncall_schedules(workspace_id,id,data,version) VALUES
   ('10000000-0000-4000-8000-000000000001','60000000-0000-4000-8000-000000000011',
    '{"primary_id":"20000000-0000-4000-8000-000000000011","secondary_id":"20000000-0000-4000-8000-000000000011"}',1);
  RAISE EXCEPTION 'identical responders accepted';
 EXCEPTION WHEN check_violation THEN NULL; END;
END $test$;
""")

    def test_notification_root_stage_and_callback_permissions(self):
        self.sql("""
INSERT INTO notifications(workspace_id,id,data,version) VALUES
 ('10000000-0000-4000-8000-000000000001','70000000-0000-4000-8000-000000000011',
  '{"root_id":"70000000-0000-4000-8000-000000000011","stage":0}',1);
DO $test$ BEGIN
 BEGIN
  INSERT INTO notifications(workspace_id,id,data,version) VALUES
   ('10000000-0000-4000-8000-000000000002','70000000-0000-4000-8000-000000000012',
    '{"root_id":"70000000-0000-4000-8000-000000000011","stage":1}',1);
  RAISE EXCEPTION 'foreign notification root accepted';
 EXCEPTION WHEN foreign_key_violation THEN NULL; END;
END $test$;
INSERT INTO notifications(workspace_id,id,data,version) VALUES
 ('10000000-0000-4000-8000-000000000001','70000000-0000-4000-8000-000000000012',
  '{"root_id":"70000000-0000-4000-8000-000000000011","stage":1}',1);
DO $test$ BEGIN
 BEGIN
  INSERT INTO notifications(workspace_id,id,data,version) VALUES
   ('10000000-0000-4000-8000-000000000001','70000000-0000-4000-8000-000000000013',
    '{"root_id":"70000000-0000-4000-8000-000000000011","stage":1}',1);
  RAISE EXCEPTION 'duplicate escalation stage accepted';
 EXCEPTION WHEN unique_violation THEN NULL; END;
 BEGIN
  INSERT INTO notifications(workspace_id,id,data,version) VALUES
   ('10000000-0000-4000-8000-000000000001','70000000-0000-4000-8000-000000000014','{}',1);
  RAISE EXCEPTION 'missing escalation identity accepted';
 EXCEPTION WHEN check_violation THEN NULL; END;
END $test$;
SET ROLE noc_schema_runtime;
DO $test$ BEGIN
 BEGIN UPDATE gateway_callbacks SET payload_hash='modified'; RAISE EXCEPTION 'callback update accepted';
 EXCEPTION WHEN insufficient_privilege THEN NULL; END;
 BEGIN DELETE FROM gateway_callbacks; RAISE EXCEPTION 'callback delete accepted';
 EXCEPTION WHEN insufficient_privilege THEN NULL; END;
END $test$;
""")

    def test_policy_definition_is_immutable_and_revision_relations_stay_local(self):
        self.sql("""
INSERT INTO policies(workspace_id,id,data,version) VALUES
 ('10000000-0000-4000-8000-000000000001','90000000-0000-4000-8000-000000000011',
  jsonb_build_object('definition',jsonb_build_object('connector_id','30000000-0000-4000-8000-000000000001','condition_key','link','severity','major'),
  'definition_hash',repeat('0',64),'policy_family_id','90000000-0000-4000-8000-000000000011','policy_revision',1,'severity','major'),1),
 ('10000000-0000-4000-8000-000000000002','90000000-0000-4000-8000-000000000012',
  jsonb_build_object('definition',jsonb_build_object('connector_id','30000000-0000-4000-8000-000000000002','condition_key','link','severity','major'),
  'definition_hash',repeat('1',64),'policy_family_id','90000000-0000-4000-8000-000000000012','policy_revision',1,'severity','major'),1);
SET ROLE noc_schema_runtime;
BEGIN;
SELECT set_config('app.workspace_id','10000000-0000-4000-8000-000000000001',true);
DO $test$ BEGIN
 BEGIN
  UPDATE policies SET data=jsonb_set(data,'{definition,severity}','"critical"')
   WHERE id='90000000-0000-4000-8000-000000000011';
  RAISE EXCEPTION 'policy definition changed in place';
 EXCEPTION WHEN check_violation THEN NULL; END;
 BEGIN
  INSERT INTO policies(workspace_id,id,data,version) VALUES
   ('10000000-0000-4000-8000-000000000001','90000000-0000-4000-8000-000000000013',
    jsonb_build_object('definition',jsonb_build_object('connector_id','30000000-0000-4000-8000-000000000001','condition_key','link','severity','major'),
    'definition_hash',repeat('2',64),'policy_family_id','90000000-0000-4000-8000-000000000012','policy_revision',2,'base_policy_id','90000000-0000-4000-8000-000000000012'),1);
  RAISE EXCEPTION 'foreign policy family accepted';
 EXCEPTION WHEN foreign_key_violation THEN NULL; END;
 UPDATE policies SET data=data||'{"preview":{"matching_alerts":1}}'::jsonb,version=version+1
  WHERE id='90000000-0000-4000-8000-000000000011';
END $test$;
COMMIT;
""")

    def test_workspace_policies_are_installed_and_forced(self):
        self.sql("""
DO $test$ DECLARE t text; BEGIN
 FOREACH t IN ARRAY ARRAY['assets','services','connectors','alerts','incidents','maintenance','runbooks','handovers','notifications','policies','event_receipts','jobs','audit_records','ui_cursors','ui_changes','incident_updates','mutations','oncall_schedules','notification_routes','gateway_callbacks','workspace_lifecycle','incident_workstreams','incident_coordination_entries','observation_receipts','check_observations','inventory_candidates','inventory_snapshots','inventory_batches','coverage_alarm_state','monitoring_templates','asset_service_links','service_catalog_entries','problems','incident_links','problem_tasks','problem_entries','monitoring_entries','monitoring_entry_sequences','retention_policies','retention_holds','retention_runs','retention_entries','deletion_ledger','evidence_checkpoints','recovery_access_receipts','recovery_evidence_receipts'] LOOP
  IF NOT EXISTS(SELECT 1 FROM pg_class WHERE relname=t AND relrowsecurity AND relforcerowsecurity) THEN RAISE EXCEPTION 'RLS missing on %',t; END IF;
  IF NOT EXISTS(SELECT 1 FROM pg_policies WHERE tablename=t AND policyname='workspace_boundary' AND qual LIKE '%app.workspace_id%' AND with_check LIKE '%app.workspace_id%') THEN RAISE EXCEPTION 'scope policy missing on %',t; END IF;
 END LOOP;
END $test$;
""")

    def test_workspace_transition_requires_enrollment_version_and_preserves_evidence(self):
        self.sql("""
INSERT INTO users(id,issuer,subject,username,name) VALUES
 ('20000000-0000-4000-8000-000000000021','local','lifecycle-admin','lifecycle-admin','Lifecycle admin');
INSERT INTO memberships(user_id,workspace_id,role,sites) VALUES
 ('20000000-0000-4000-8000-000000000021','10000000-0000-4000-8000-000000000001','admin','[]');
SET ROLE noc_schema_runtime;
BEGIN;
SELECT set_config('app.workspace_id','10000000-0000-4000-8000-000000000001',true);
DO $test$ BEGIN
 BEGIN UPDATE workspaces SET state='archived'; RAISE EXCEPTION 'unrestricted workspace update allowed';
 EXCEPTION WHEN insufficient_privilege THEN NULL; END;
 BEGIN PERFORM transition_workspace('10000000-0000-4000-8000-000000000001',NULL,'suspended',1,'Unenrolled database caller',730);
 RAISE EXCEPTION 'runtime bypassed actor enrollment'; EXCEPTION WHEN insufficient_privilege THEN NULL; END;
 BEGIN PERFORM transition_workspace('10000000-0000-4000-8000-000000000001','20000000-0000-4000-8000-000000000021','suspended',1,NULL,730);
 RAISE EXCEPTION 'null lifecycle reason accepted'; EXCEPTION WHEN invalid_parameter_value THEN NULL; END;
END $test$;
SELECT transition_workspace('10000000-0000-4000-8000-000000000001','20000000-0000-4000-8000-000000000021','suspended',1,'Suspend test',730);
DO $test$ BEGIN
 BEGIN PERFORM transition_workspace('10000000-0000-4000-8000-000000000001','20000000-0000-4000-8000-000000000021','active',1,'Stale test',730);
 RAISE EXCEPTION 'stale workspace version accepted'; EXCEPTION WHEN serialization_failure THEN NULL; END;
 IF NOT EXISTS(SELECT 1 FROM workspace_lifecycle WHERE version=2 AND next_state='suspended') THEN RAISE EXCEPTION 'lifecycle evidence missing';END IF;
 IF NOT EXISTS(SELECT 1 FROM connectors WHERE workspace_id='10000000-0000-4000-8000-000000000001') THEN RAISE EXCEPTION 'evidence removed';END IF;
 BEGIN UPDATE workspace_lifecycle SET actor='modified'; RAISE EXCEPTION 'lifecycle update allowed';
 EXCEPTION WHEN insufficient_privilege THEN NULL; END;
END $test$;
SELECT transition_workspace('10000000-0000-4000-8000-000000000001','20000000-0000-4000-8000-000000000021','active',2,'Resume test',730);
COMMIT;
""")

    def test_major_incident_relations_history_and_archive_obligations(self):
        self.sql("""
BEGIN;
INSERT INTO users(id,issuer,subject,username,name) VALUES
 ('20000000-0000-4000-8000-000000000031','local','command-31','command-31','Commander'),
 ('20000000-0000-4000-8000-000000000032','local','comms-32','comms-32','Comms'),
 ('20000000-0000-4000-8000-000000000033','local','foreign-33','foreign-33','Foreign');
INSERT INTO memberships(user_id,workspace_id,role,sites) VALUES
 ('20000000-0000-4000-8000-000000000031','10000000-0000-4000-8000-000000000001','admin','[]'),
 ('20000000-0000-4000-8000-000000000032','10000000-0000-4000-8000-000000000001','operator','[]'),
 ('20000000-0000-4000-8000-000000000033','10000000-0000-4000-8000-000000000002','lead','[]');
SET LOCAL ROLE noc_schema_runtime;
SELECT set_config('app.workspace_id','10000000-0000-4000-8000-000000000001',true);
INSERT INTO incidents(workspace_id,id,data,version) VALUES
 ('10000000-0000-4000-8000-000000000001','60000000-0000-4000-8000-000000000031',
 '{"state":"closed","major":{"active":false,"review_state":"scheduled","commander_id":"20000000-0000-4000-8000-000000000031","communications_lead_id":"20000000-0000-4000-8000-000000000032"}}',1);
INSERT INTO incident_coordination_entries(workspace_id,id,incident_id,incident_version,actor_id,data) VALUES
 ('10000000-0000-4000-8000-000000000001','70000000-0000-4000-8000-000000000031','60000000-0000-4000-8000-000000000031',2,'20000000-0000-4000-8000-000000000031','{"audience":"restricted","body":"Retained command evidence"}');
DO $test$ BEGIN
 BEGIN UPDATE incident_coordination_entries SET data='{}'; RAISE EXCEPTION 'coordination history rewritten'; EXCEPTION WHEN insufficient_privilege THEN NULL; END;
 BEGIN DELETE FROM incident_coordination_entries; RAISE EXCEPTION 'coordination history deleted'; EXCEPTION WHEN insufficient_privilege THEN NULL; END;
 BEGIN UPDATE incidents SET data=jsonb_set(data,'{major,communications_lead_id}','"20000000-0000-4000-8000-000000000033"');
 RAISE EXCEPTION 'foreign communications owner assigned'; EXCEPTION WHEN foreign_key_violation THEN NULL; END;
 BEGIN INSERT INTO incident_workstreams(workspace_id,id,incident_id,data,version) VALUES
 ('10000000-0000-4000-8000-000000000001','80000000-0000-4000-8000-000000000031','60000000-0000-4000-8000-000000000031','{"incident_id":"60000000-0000-4000-8000-000000000031","kind":"technical","state":"active","lead_id":"20000000-0000-4000-8000-000000000033"}',1);
 RAISE EXCEPTION 'foreign workstream owner assigned'; EXCEPTION WHEN foreign_key_violation THEN NULL; END;
END $test$;
SELECT transition_workspace('10000000-0000-4000-8000-000000000001','20000000-0000-4000-8000-000000000031','suspended',1,'Archive review',730);
DO $test$ BEGIN
 BEGIN PERFORM transition_workspace('10000000-0000-4000-8000-000000000001','20000000-0000-4000-8000-000000000031','archived',2,'Pending review',730);
 RAISE EXCEPTION 'scheduled review abandoned at archival'; EXCEPTION WHEN check_violation THEN NULL; END;
END $test$;
UPDATE incidents SET data=jsonb_set(data,'{major,review_state}','"recorded"');
SELECT transition_workspace('10000000-0000-4000-8000-000000000001','20000000-0000-4000-8000-000000000031','archived',2,'Review completed',730);
ROLLBACK;
""")

    def test_inventory_bulk_projection_and_snapshot_evidence_are_scoped(self):
        self.sql("""
BEGIN;
SET LOCAL ROLE noc_schema_runtime;
SELECT set_config('app.workspace_id','10000000-0000-4000-8000-000000000001',true);
INSERT INTO inventory_snapshots(workspace_id,id,connector_id,scope_hash,observed_at,expected_count) VALUES
 ('10000000-0000-4000-8000-000000000001','91000000-0000-4000-8000-000000000001','30000000-0000-4000-8000-000000000001','scope','2026-11-03T12:00:00.123456789Z',1);
INSERT INTO inventory_batches(workspace_id,snapshot_id,connector_id,batch_index,payload_hash,items) VALUES
 ('10000000-0000-4000-8000-000000000001','91000000-0000-4000-8000-000000000001','30000000-0000-4000-8000-000000000001',0,'hash','[]');
INSERT INTO inventory_candidates(workspace_id,id,data,version) SELECT '10000000-0000-4000-8000-000000000001',v.id,v.data,v.expected_version+1
 FROM jsonb_to_recordset('[{"id":"91000000-0000-4000-8000-000000000002","data":{"id":"91000000-0000-4000-8000-000000000002","connector_id":"30000000-0000-4000-8000-000000000001","source_id":"inventory-sql-host","name":"first","version":1},"expected_version":0}]'::jsonb) AS v(id uuid,data jsonb,expected_version bigint)
 ON CONFLICT(workspace_id,id) DO UPDATE SET data=EXCLUDED.data,version=EXCLUDED.version WHERE inventory_candidates.version=EXCLUDED.version-1;
INSERT INTO inventory_candidates(workspace_id,id,data,version) SELECT '10000000-0000-4000-8000-000000000001',v.id,v.data,v.expected_version+1
 FROM jsonb_to_recordset('[{"id":"91000000-0000-4000-8000-000000000002","data":{"id":"91000000-0000-4000-8000-000000000002","connector_id":"30000000-0000-4000-8000-000000000001","source_id":"inventory-sql-host","name":"second","version":2},"expected_version":1}]'::jsonb) AS v(id uuid,data jsonb,expected_version bigint)
 ON CONFLICT(workspace_id,id) DO UPDATE SET data=EXCLUDED.data,version=EXCLUDED.version WHERE inventory_candidates.version=EXCLUDED.version-1;
DO $test$ BEGIN
 IF NOT EXISTS(SELECT 1 FROM inventory_candidates WHERE version=2 AND data->>'name'='second') THEN RAISE EXCEPTION 'bulk projection not versioned';END IF;
 IF NOT EXISTS(SELECT 1 FROM inventory_snapshots WHERE observed_at='2026-11-03T12:00:00.123456789Z') THEN RAISE EXCEPTION 'source clock precision lost';END IF;
 BEGIN UPDATE inventory_batches SET payload_hash='changed'; RAISE EXCEPTION 'snapshot batch changed';EXCEPTION WHEN insufficient_privilege THEN NULL;END;
 BEGIN UPDATE inventory_snapshots SET expected_count=0; RAISE EXCEPTION 'snapshot manifest changed';EXCEPTION WHEN insufficient_privilege THEN NULL;END;
 BEGIN INSERT INTO inventory_candidates(workspace_id,id,data,version) VALUES
 ('10000000-0000-4000-8000-000000000001','91000000-0000-4000-8000-000000000003','{"connector_id":"30000000-0000-4000-8000-000000000002","source_id":"foreign"}',1);
 RAISE EXCEPTION 'inventory source crossed workspace';EXCEPTION WHEN foreign_key_violation THEN NULL;END;
END $test$;
ROLLBACK;
""")

    def test_observation_workspace_connector_relations_and_append_only_receipts(self):
        self.sql("""
BEGIN;
SET LOCAL ROLE noc_schema_runtime;
SELECT set_config('app.workspace_id','10000000-0000-4000-8000-000000000001',true);
INSERT INTO assets(workspace_id,id,data,version) VALUES
 ('10000000-0000-4000-8000-000000000001','50000000-0000-4000-8000-000000000091','{"source_id":"observation-host","connector_id":"30000000-0000-4000-8000-000000000001"}',1);
INSERT INTO observation_receipts(workspace_id,id,connector_id,source_observation_id,payload_hash,data) VALUES
 ('10000000-0000-4000-8000-000000000001','90000000-0000-4000-8000-000000000091','30000000-0000-4000-8000-000000000001','obs:1','hash','{}');
INSERT INTO check_observations(workspace_id,asset_id,connector_id,check_key,data) VALUES
 ('10000000-0000-4000-8000-000000000001','50000000-0000-4000-8000-000000000091','30000000-0000-4000-8000-000000000001','check:1','{}');
DO $test$ BEGIN
 BEGIN UPDATE observation_receipts SET data='{}'; RAISE EXCEPTION 'observation receipt overwritten'; EXCEPTION WHEN insufficient_privilege THEN NULL; END;
 BEGIN DELETE FROM observation_receipts; RAISE EXCEPTION 'observation receipt removed'; EXCEPTION WHEN insufficient_privilege THEN NULL; END;
 BEGIN INSERT INTO check_observations(workspace_id,asset_id,connector_id,check_key,data) VALUES
 ('10000000-0000-4000-8000-000000000002','50000000-0000-4000-8000-000000000091','30000000-0000-4000-8000-000000000002','check:2','{}');
 RAISE EXCEPTION 'check crossed asset workspace'; EXCEPTION WHEN foreign_key_violation OR insufficient_privilege THEN NULL; END;
 BEGIN INSERT INTO check_observations(workspace_id,asset_id,connector_id,check_key,data) VALUES
 ('10000000-0000-4000-8000-000000000001','50000000-0000-4000-8000-000000000091','30000000-0000-4000-8000-000000000002','check:2','{}');
 RAISE EXCEPTION 'check changed asset source'; EXCEPTION WHEN foreign_key_violation THEN NULL; END;
END $test$;
ROLLBACK;
""")

    def test_service_catalogue_evidence_owners_relationships_and_assessment_scope(self):
        self.sql("""
BEGIN;
INSERT INTO users(id,issuer,subject,username,name) VALUES
 ('20000000-0000-4000-8000-000000000084','local','catalog-local','catalog-local','Local owner'),
 ('20000000-0000-4000-8000-000000000085','local','catalog-foreign','catalog-foreign','Foreign owner');
INSERT INTO memberships(user_id,workspace_id,role,sites) VALUES
 ('20000000-0000-4000-8000-000000000084','10000000-0000-4000-8000-000000000001','lead','[]'),
 ('20000000-0000-4000-8000-000000000085','10000000-0000-4000-8000-000000000002','lead','[]');
INSERT INTO services(workspace_id,id,data,version) VALUES
 ('10000000-0000-4000-8000-000000000001','a0000000-0000-4000-8000-000000000084','{"record_type":"service","name":"Core service","site":"Tripoli DC"}',1),
 ('10000000-0000-4000-8000-000000000002','a0000000-0000-4000-8000-000000000085','{"record_type":"service","name":"Foreign service"}',1);
INSERT INTO assets(workspace_id,id,data,version) VALUES
 ('10000000-0000-4000-8000-000000000001','50000000-0000-4000-8000-000000000084','{"source_id":"service-proof-host","connector_id":"30000000-0000-4000-8000-000000000001"}',1);
SET LOCAL ROLE noc_schema_runtime;
SELECT set_config('app.workspace_id','10000000-0000-4000-8000-000000000001',true);
DO $test$ DECLARE catalog jsonb:='{"state":"approved","revision":1,"definition":{"business_owner_id":"20000000-0000-4000-8000-000000000084","technical_owner_id":"20000000-0000-4000-8000-000000000084"}}';foreign_catalog jsonb; BEGIN
 BEGIN UPDATE services SET data=data||jsonb_build_object('service_catalog',catalog),version=2 WHERE id='a0000000-0000-4000-8000-000000000084';
 RAISE EXCEPTION 'catalogue activation had no evidence'; EXCEPTION WHEN check_violation THEN NULL; END;
 INSERT INTO service_catalog_entries(workspace_id,id,service_id,service_version,data) VALUES
 ('10000000-0000-4000-8000-000000000001','b0000000-0000-4000-8000-000000000084','a0000000-0000-4000-8000-000000000084',2,jsonb_build_object('kind','approved','catalog',catalog));
 UPDATE services SET data=data||jsonb_build_object('service_catalog',catalog),version=2 WHERE id='a0000000-0000-4000-8000-000000000084';
 BEGIN UPDATE services SET data=jsonb_set(data,'{service_catalog,definition,criticality}','"low"'),version=3 WHERE id='a0000000-0000-4000-8000-000000000084';
 RAISE EXCEPTION 'approved snapshot changed in place'; EXCEPTION WHEN check_violation THEN NULL; END;
 foreign_catalog:=jsonb_set(catalog,'{definition,business_owner_id}','"20000000-0000-4000-8000-000000000085"');
 BEGIN INSERT INTO service_catalog_entries(workspace_id,id,service_id,service_version,data) VALUES
 ('10000000-0000-4000-8000-000000000001','b0000000-0000-4000-8000-000000000085','a0000000-0000-4000-8000-000000000084',3,jsonb_build_object('kind','approved','catalog',foreign_catalog));
 UPDATE services SET data=data||jsonb_build_object('service_catalog',foreign_catalog),version=3 WHERE id='a0000000-0000-4000-8000-000000000084';
 RAISE EXCEPTION 'foreign business owner assigned'; EXCEPTION WHEN foreign_key_violation THEN NULL; END;
 BEGIN UPDATE service_catalog_entries SET data='{}'; RAISE EXCEPTION 'catalogue history rewritten'; EXCEPTION WHEN insufficient_privilege THEN NULL; END;
 BEGIN DELETE FROM service_catalog_entries; RAISE EXCEPTION 'catalogue history removed'; EXCEPTION WHEN insufficient_privilege THEN NULL; END;
 INSERT INTO asset_service_links(workspace_id,id,data,version) VALUES
 ('10000000-0000-4000-8000-000000000001','c0000000-0000-4000-8000-000000000084','{"record_type":"asset_service_link","asset_id":"50000000-0000-4000-8000-000000000084","service_id":"a0000000-0000-4000-8000-000000000084","state":"proposed","site":"Tripoli DC"}',1);
 BEGIN INSERT INTO asset_service_links(workspace_id,id,data,version) VALUES
 ('10000000-0000-4000-8000-000000000001','c0000000-0000-4000-8000-000000000085','{"record_type":"asset_service_link","asset_id":"50000000-0000-4000-8000-000000000084","service_id":"a0000000-0000-4000-8000-000000000084","state":"approved"}',1);
 RAISE EXCEPTION 'duplicate live relationship allowed'; EXCEPTION WHEN unique_violation THEN NULL; END;
 BEGIN UPDATE asset_service_links SET data=jsonb_set(data,'{service_id}','"a0000000-0000-4000-8000-000000000085"');
 RAISE EXCEPTION 'relationship pair changed'; EXCEPTION WHEN check_violation THEN NULL; END;
 BEGIN INSERT INTO asset_service_links(workspace_id,id,data,version) VALUES
 ('10000000-0000-4000-8000-000000000001','c0000000-0000-4000-8000-000000000086','{"record_type":"asset_service_link","asset_id":"50000000-0000-4000-8000-000000000084","service_id":"a0000000-0000-4000-8000-000000000085","state":"proposed"}',1);
 RAISE EXCEPTION 'foreign service related'; EXCEPTION WHEN foreign_key_violation THEN NULL; END;
 UPDATE asset_service_links SET data=data||'{"state":"approved"}',version=2;
 IF (SELECT count(*) FROM asset_service_links WHERE workspace_id='10000000-0000-4000-8000-000000000001' AND asset_id='50000000-0000-4000-8000-000000000084' AND service_id='a0000000-0000-4000-8000-000000000084' AND data->>'state' IN ('proposed','approved'))<>1 THEN RAISE EXCEPTION 'indexed pair lookup failed';END IF;
 BEGIN DELETE FROM asset_service_links; RAISE EXCEPTION 'relationship provenance removed'; EXCEPTION WHEN insufficient_privilege THEN NULL; END;
 BEGIN INSERT INTO incidents(workspace_id,id,data,version) VALUES
 ('10000000-0000-4000-8000-000000000001','d0000000-0000-4000-8000-000000000084','{"priority_assessment":{"service_id":"a0000000-0000-4000-8000-000000000085"}}',1);
 RAISE EXCEPTION 'assessment crossed service workspace'; EXCEPTION WHEN foreign_key_violation THEN NULL; END;
END $test$;
ROLLBACK;
""")

    def test_coverage_history_attribution_permissions_and_keyset_query(self):
        source = (ROOT / "backend/internal/platform/coverage_history.go").read_text()
        query = re.search(r'`(SELECT data FROM observation_receipts[\s\S]*?)`', source).group(1)
        values = {
            "1": "'10000000-0000-4000-8000-000000000001'::uuid",
            "2": "'50000000-0000-4000-8000-000000000083'::uuid",
            "3": "'90000000-0000-4000-8000-000000000083'::text",
            "4": "'2026-11-03T12:00:00.1Z'::timestamptz",
            "5": "'check:1'::text", "6": "ARRAY['Tripoli DC']::text[]", "7": "3"
        }
        bound_query = re.sub(r'\$([1-7])\b', lambda match: values[match.group(1)], query)
        self.sql("""
BEGIN;
SET LOCAL ROLE noc_schema_runtime;
SELECT set_config('app.workspace_id','10000000-0000-4000-8000-000000000001',true);
INSERT INTO assets(workspace_id,id,data,version) VALUES
 ('10000000-0000-4000-8000-000000000001','50000000-0000-4000-8000-000000000083','{"source_id":"history-host","connector_id":"30000000-0000-4000-8000-000000000001"}',1);
INSERT INTO observation_receipts(workspace_id,id,connector_id,source_observation_id,payload_hash,data,created_at)
 SELECT '10000000-0000-4000-8000-000000000001',('90000000-0000-4000-8000-00000000008'||n)::uuid,'30000000-0000-4000-8000-000000000001','history:'||n,'hash',
 jsonb_build_object('asset_id','50000000-0000-4000-8000-000000000083','site',CASE WHEN n=5 THEN 'Benghazi edge' ELSE 'Tripoli DC' END,'receipt_id','90000000-0000-4000-8000-00000000008'||n,'observation',jsonb_build_object('check_key',CASE WHEN n=4 THEN 'check:2' ELSE 'check:1' END)),
 CASE WHEN n<3 THEN '2026-11-03T12:00:00.000001Z'::timestamptz ELSE '2026-11-03T12:00:00.1Z'::timestamptz END
 FROM generate_series(1,5) AS n;
INSERT INTO observation_receipts(workspace_id,id,connector_id,source_observation_id,payload_hash,data) VALUES
 ('10000000-0000-4000-8000-000000000001','90000000-0000-4000-8000-000000000086','30000000-0000-4000-8000-000000000001','history:legacy','hash','{}');
CREATE TEMP TABLE history_query_result ON COMMIT DROP AS
""" + bound_query + """;
DO $test$ BEGIN
 IF (SELECT count(*) FROM history_query_result)<>2 THEN RAISE EXCEPTION 'keyset/check/site scope failed'; END IF;
 IF (SELECT data->>'receipt_id' FROM history_query_result LIMIT 1)<>'90000000-0000-4000-8000-000000000082' THEN RAISE EXCEPTION 'timestamp/UUID admission ordering failed'; END IF;
 IF (SELECT asset_id FROM observation_receipts WHERE source_observation_id='history:legacy') IS NOT NULL THEN RAISE EXCEPTION 'legacy receipt attributed'; END IF;
 IF NOT EXISTS(SELECT 1 FROM pg_indexes WHERE indexname='observation_history_page') OR NOT EXISTS(SELECT 1 FROM pg_indexes WHERE indexname='observation_history_check_page') THEN RAISE EXCEPTION 'bounded history indexes missing'; END IF;
 BEGIN UPDATE observation_receipts SET data=jsonb_set(data,'{asset_id}','"50000000-0000-4000-8000-000000000099"'); RAISE EXCEPTION 'history attribution rewritten'; EXCEPTION WHEN insufficient_privilege THEN NULL; END;
 BEGIN DELETE FROM observation_receipts; RAISE EXCEPTION 'history removed by runtime'; EXCEPTION WHEN insufficient_privilege THEN NULL; END;
 BEGIN INSERT INTO observation_receipts(workspace_id,id,connector_id,source_observation_id,payload_hash,data) VALUES
 ('10000000-0000-4000-8000-000000000002','90000000-0000-4000-8000-000000000087','30000000-0000-4000-8000-000000000002','history:foreign','hash','{"asset_id":"50000000-0000-4000-8000-000000000083"}');
 RAISE EXCEPTION 'history attribution crossed workspace'; EXCEPTION WHEN foreign_key_violation OR insufficient_privilege THEN NULL; END;
END $test$;
ROLLBACK;
""")

    def test_monitoring_template_immutable_definitions_and_workspace_bindings(self):
        self.sql("""
BEGIN;
INSERT INTO monitoring_templates(workspace_id,id,data,version) VALUES
 ('10000000-0000-4000-8000-000000000001','a0000000-0000-4000-8000-000000000081',jsonb_build_object('record_type','monitoring_template','template_family_id','a0000000-0000-4000-8000-000000000081','template_revision',1,'definition_hash',repeat('a',64),'name','Shared proof','site','','definition',jsonb_build_object('slots',jsonb_build_array(jsonb_build_object('key','connectivity','max_age_seconds',300)))),1),
 ('10000000-0000-4000-8000-000000000002','a0000000-0000-4000-8000-000000000082',jsonb_build_object('record_type','monitoring_template','template_family_id','a0000000-0000-4000-8000-000000000082','template_revision',1,'definition_hash',repeat('b',64),'name','Foreign proof','site','','definition',jsonb_build_object('slots',jsonb_build_array(jsonb_build_object('key','connectivity','max_age_seconds',300)))),1);
SET LOCAL ROLE noc_schema_runtime;
SELECT set_config('app.workspace_id','10000000-0000-4000-8000-000000000001',true);
DO $test$ BEGIN
 BEGIN
  UPDATE monitoring_templates SET data=jsonb_set(data,'{definition,slots}','[]') WHERE id='a0000000-0000-4000-8000-000000000081';
  RAISE EXCEPTION 'template definition edited in place'; EXCEPTION WHEN check_violation THEN NULL;
 END;
 BEGIN
  UPDATE monitoring_templates SET data=data||'{"name":"Changed immutable name"}'::jsonb WHERE id='a0000000-0000-4000-8000-000000000081';
  RAISE EXCEPTION 'template metadata edited in place'; EXCEPTION WHEN check_violation THEN NULL;
 END;
 BEGIN
  DELETE FROM monitoring_templates; RAISE EXCEPTION 'retained template deleted'; EXCEPTION WHEN insufficient_privilege THEN NULL;
 END;
 BEGIN
  INSERT INTO assets(workspace_id,id,data,version) VALUES
   ('10000000-0000-4000-8000-000000000001','50000000-0000-4000-8000-000000000081','{"source_id":"template-proof-81","connector_id":"30000000-0000-4000-8000-000000000001","monitoring_profile_candidate":{"template_id":"a0000000-0000-4000-8000-000000000082"}}',1);
  RAISE EXCEPTION 'candidate bound foreign workspace template'; EXCEPTION WHEN foreign_key_violation THEN NULL;
 END;
 BEGIN
  INSERT INTO assets(workspace_id,id,data,version) VALUES
   ('10000000-0000-4000-8000-000000000001','50000000-0000-4000-8000-000000000082','{"source_id":"template-proof-82","connector_id":"30000000-0000-4000-8000-000000000001","monitoring_profile":{"template_id":"a0000000-0000-4000-8000-000000000082"}}',1);
  RAISE EXCEPTION 'active profile bound foreign workspace template'; EXCEPTION WHEN foreign_key_violation THEN NULL;
 END;
 UPDATE monitoring_templates SET data=data||'{"state":"approved","approved_by":"20000000-0000-4000-8000-000000000011"}'::jsonb,version=version+1 WHERE id='a0000000-0000-4000-8000-000000000081';
END $test$;
ROLLBACK;
""")

    def test_coverage_alarm_relations_schedule_and_worker_kind(self):
        self.sql("""
BEGIN;
INSERT INTO assets(workspace_id,id,data,version) VALUES
 ('10000000-0000-4000-8000-000000000001','50000000-0000-4000-8000-000000000071','{"source_id":"coverage-host-71","connector_id":"30000000-0000-4000-8000-000000000001"}',1),
 ('10000000-0000-4000-8000-000000000001','50000000-0000-4000-8000-000000000072','{"source_id":"coverage-host-72","connector_id":"30000000-0000-4000-8000-000000000001"}',1),
 ('10000000-0000-4000-8000-000000000002','50000000-0000-4000-8000-000000000073','{"source_id":"coverage-host-73","connector_id":"30000000-0000-4000-8000-000000000002"}',1);
INSERT INTO alerts(workspace_id,id,data,version) VALUES
 ('10000000-0000-4000-8000-000000000001','80000000-0000-4000-8000-000000000071','{"asset_id":"50000000-0000-4000-8000-000000000071","connector_id":"30000000-0000-4000-8000-000000000001","condition_key":"noc:coverage:item-71","occurrence_id":"coverage-71","origin":"coverage"}',1);
SET LOCAL ROLE noc_schema_runtime;
SELECT set_config('app.workspace_id','10000000-0000-4000-8000-000000000001',true);
INSERT INTO coverage_alarm_state(workspace_id,asset_id,check_key,data) VALUES
 ('10000000-0000-4000-8000-000000000001','50000000-0000-4000-8000-000000000071','item-71','{"alert_id":"80000000-0000-4000-8000-000000000071","profile_revision":1}');
INSERT INTO coverage_due_metadata(workspace_id,asset_id,due_at) VALUES
 ('10000000-0000-4000-8000-000000000001','50000000-0000-4000-8000-000000000071',now()-interval '60 seconds');
DO $test$ BEGIN
 BEGIN
  INSERT INTO coverage_alarm_state(workspace_id,asset_id,check_key,data) VALUES
   ('10000000-0000-4000-8000-000000000001','50000000-0000-4000-8000-000000000072','item-72','{"alert_id":"80000000-0000-4000-8000-000000000071"}');
  RAISE EXCEPTION 'coverage alert attached to the wrong asset'; EXCEPTION WHEN foreign_key_violation THEN NULL;
 END;
 BEGIN
  INSERT INTO coverage_due_metadata(workspace_id,asset_id,due_at) VALUES
   ('10000000-0000-4000-8000-000000000001','50000000-0000-4000-8000-000000000073',now());
  RAISE EXCEPTION 'coverage schedule attached to a foreign workspace asset'; EXCEPTION WHEN foreign_key_violation THEN NULL;
 END;
 IF NOT EXISTS(SELECT 1 FROM coverage_due_metadata WHERE due_at<now()) THEN RAISE EXCEPTION 'due schedule not retained'; END IF;
 UPDATE coverage_alarm_state SET data=data-'alert_id';
 IF EXISTS(SELECT 1 FROM coverage_alarm_state WHERE alert_id IS NOT NULL) THEN RAISE EXCEPTION 'recovery failed to release active relation'; END IF;
 DELETE FROM coverage_alarm_state;
 DELETE FROM coverage_due_metadata WHERE workspace_id='10000000-0000-4000-8000-000000000001';
END $test$;
INSERT INTO worker_heartbeats(worker_id,kind,last_success_at) VALUES('coverage-schema-proof','coverage',now());
ROLLBACK;
""")

    def test_backlog_admission_age_is_independent_of_runtime_lease_updates(self):
        self.sql("""
BEGIN;
SET LOCAL ROLE noc_schema_runtime;
SELECT set_config('app.workspace_id','10000000-0000-4000-8000-000000000001',true);
INSERT INTO event_receipts(workspace_id,id,connector_id,source_event_id,payload_hash,event,status,created_at) VALUES
 ('10000000-0000-4000-8000-000000000001','90000000-0000-4000-8000-000000000041','30000000-0000-4000-8000-000000000001','age-test','age-hash','{}','accepted',now()-interval '60 seconds');
INSERT INTO jobs(workspace_id,id,receipt_id) VALUES
 ('10000000-0000-4000-8000-000000000001','90000000-0000-4000-8000-000000000042','90000000-0000-4000-8000-000000000041');
INSERT INTO job_ready_metadata(workspace_id,job_id,due_at,accepted_at) SELECT workspace_id,'90000000-0000-4000-8000-000000000042',now(),created_at FROM event_receipts WHERE id='90000000-0000-4000-8000-000000000041';
UPDATE job_ready_metadata SET due_at=now()+interval '5 minutes' WHERE job_id='90000000-0000-4000-8000-000000000042';
DO $test$ BEGIN
 IF NOT EXISTS(SELECT 1 FROM job_ready_metadata WHERE accepted_at<now()-interval '5 seconds' AND due_at>now()) THEN RAISE EXCEPTION 'lease concealed admission age';END IF;
 BEGIN UPDATE job_ready_metadata SET accepted_at=now(); RAISE EXCEPTION 'runtime reset admission time'; EXCEPTION WHEN insufficient_privilege THEN NULL; END;
 BEGIN INSERT INTO job_ready_metadata(workspace_id,job_id,due_at,accepted_at) VALUES
 ('10000000-0000-4000-8000-000000000002','90000000-0000-4000-8000-000000000042',now(),now());
 RAISE EXCEPTION 'backlog metadata crossed job workspace'; EXCEPTION WHEN foreign_key_violation THEN NULL; END;
END $test$;
ROLLBACK;
""")


    def test_problem_links_composite_scope_provenance_and_shared_external_cases(self):
        self.sql("""
BEGIN;
DO $test$ DECLARE w uuid:=gen_random_uuid(); w2 uuid:=gen_random_uuid(); u uuid:=gen_random_uuid(); p uuid:=gen_random_uuid(); i uuid:=gen_random_uuid(); i2 uuid:=gen_random_uuid(); a uuid:=gen_random_uuid(); l uuid:=gen_random_uuid(); d jsonb; BEGIN
 INSERT INTO workspaces(id,name) VALUES(w,'Problem test'),(w2,'Foreign problem test');
 INSERT INTO users(id,issuer,subject,username,name) VALUES(u,'local',u::text,u::text,'Problem owner');
 INSERT INTO memberships(user_id,workspace_id,role,sites) VALUES(u,w,'engineer','[]');
 INSERT INTO problems(workspace_id,id,data,version) VALUES(w,p,jsonb_build_object('id',p,'version',1,'owner_id',u,'state','open'),1);
 INSERT INTO incidents(workspace_id,id,data,version) VALUES(w,i,'{"state":"open"}',1),(w,i2,'{"state":"open"}',1);
 INSERT INTO alerts(workspace_id,id,data,version) VALUES(w2,a,'{"state":"firing"}',1);
 d:=jsonb_build_object('id',l,'version',1,'incident_id',i,'link_kind','alert','target_id',a,'state','active','audience','operational');
 BEGIN INSERT INTO incident_links(workspace_id,id,data,version) VALUES(w,l,d,1); RAISE EXCEPTION 'cross-workspace alert linked'; EXCEPTION WHEN foreign_key_violation THEN NULL; END;
 d:=jsonb_build_object('id',l,'version',1,'incident_id',i,'link_kind','problem','target_id',p,'state','active','audience','operational');
 INSERT INTO incident_links(workspace_id,id,data,version) VALUES(w,l,d,1);
 BEGIN UPDATE incident_links SET data=jsonb_set(data,'{relation}','"different"') WHERE id=l; RAISE EXCEPTION 'link provenance changed'; EXCEPTION WHEN check_violation THEN NULL; END;
 BEGIN INSERT INTO incident_links(workspace_id,id,data,version) VALUES(w,gen_random_uuid(),d,1); RAISE EXCEPTION 'link identity mismatch accepted'; EXCEPTION WHEN check_violation THEN NULL; END;
 UPDATE incident_links SET data=data||'{"state":"retired","version":2}',version=2 WHERE id=l;
 BEGIN UPDATE incident_links SET data=data||'{"state":"active","version":3}',version=3 WHERE id=l; RAISE EXCEPTION 'retired link resurrected'; EXCEPTION WHEN check_violation THEN NULL; END;
 l:=gen_random_uuid();d:=jsonb_build_object('id',l,'version',1,'incident_id',i,'link_kind','carrier','system_ref','local/carrier','record_ref','C-1','state','active','audience','operational');
 INSERT INTO incident_links(workspace_id,id,data,version) VALUES(w,l,d,1);
 l:=gen_random_uuid();d:=d||jsonb_build_object('id',l,'incident_id',i2);INSERT INTO incident_links(workspace_id,id,data,version) VALUES(w,l,d,1);
 l:=gen_random_uuid();d:=d||jsonb_build_object('id',l,'target_id',p);BEGIN INSERT INTO incident_links(workspace_id,id,data,version) VALUES(w,l,d,1); RAISE EXCEPTION 'external/internal shape accepted'; EXCEPTION WHEN check_violation THEN NULL; END;
 l:=gen_random_uuid();d:=jsonb_build_object('id',l,'version',1,'incident_id',i,'link_kind','incident','target_id',i2,'state','active','audience','operational');INSERT INTO incident_links(workspace_id,id,data,version) VALUES(w,l,d,1);
 l:=gen_random_uuid();d:=d||jsonb_build_object('id',l,'incident_id',i2,'target_id',i);BEGIN INSERT INTO incident_links(workspace_id,id,data,version) VALUES(w,l,d,1); RAISE EXCEPTION 'unordered incident duplicate accepted'; EXCEPTION WHEN unique_violation THEN NULL; END;
END $test$;
ROLLBACK;
""")

    def test_problem_ownership_tasks_history_and_archive_guards(self):
        self.sql("""
BEGIN;
DO $test$ DECLARE w uuid:=gen_random_uuid(); w2 uuid:=gen_random_uuid(); u uuid:=gen_random_uuid(); p uuid:=gen_random_uuid(); task uuid:=gen_random_uuid(); d jsonb; BEGIN
 INSERT INTO workspaces(id,name) VALUES(w,'Problem archive test'),(w2,'Foreign problem owner');
 INSERT INTO users(id,issuer,subject,username,name) VALUES(u,'local',u::text,u::text,'Problem owner');INSERT INTO memberships(user_id,workspace_id,role,sites) VALUES(u,w,'engineer','[]');
 d:=jsonb_build_object('id',p,'version',1,'owner_id',u,'state','open');
 BEGIN INSERT INTO problems(workspace_id,id,data,version) VALUES(w2,p,d,1); RAISE EXCEPTION 'foreign problem owner accepted'; EXCEPTION WHEN foreign_key_violation THEN NULL; END;
 INSERT INTO problems(workspace_id,id,data,version) VALUES(w,p,d,1);
 BEGIN UPDATE workspaces SET state='archived' WHERE id=w; RAISE EXCEPTION 'open investigation archived'; EXCEPTION WHEN check_violation THEN NULL; END;
 INSERT INTO problem_tasks(workspace_id,id,problem_id,data,version) VALUES(w,task,p,jsonb_build_object('id',task,'problem_id',p,'version',1,'owner_id',u,'kind','corrective','state','active','audience','operational'),1);
 BEGIN INSERT INTO problem_tasks(workspace_id,id,problem_id,data,version) VALUES(w2,task,p,jsonb_build_object('id',task,'problem_id',p,'version',1,'owner_id',u,'kind','corrective','state','active','audience','operational'),1);RAISE EXCEPTION 'foreign task accepted';EXCEPTION WHEN foreign_key_violation THEN NULL;END;
 UPDATE problems SET data=data||'{"state":"closed","version":2}',version=2 WHERE id=p;
 BEGIN UPDATE workspaces SET state='archived' WHERE id=w; RAISE EXCEPTION 'active corrective commitment archived'; EXCEPTION WHEN check_violation THEN NULL; END;
 UPDATE problem_tasks SET data=data||'{"state":"done","version":2}',version=2 WHERE id=task;
 INSERT INTO problem_entries(workspace_id,id,problem_id,problem_version,data) VALUES(w,gen_random_uuid(),p,2,'{"audience":"operational"}');
END $test$;
SET ROLE noc_schema_runtime;
DO $test$ DECLARE t text; BEGIN
 FOREACH t IN ARRAY ARRAY['problems','incident_links','problem_tasks','problem_entries'] LOOP
  IF has_table_privilege(current_user,t,'DELETE') THEN RAISE EXCEPTION 'retained evidence delete allowed on %',t;END IF;
 END LOOP;
 BEGIN UPDATE problem_entries SET data='{}';RAISE EXCEPTION 'problem history altered';EXCEPTION WHEN insufficient_privilege THEN NULL;END;
 BEGIN DELETE FROM problem_entries;RAISE EXCEPTION 'problem history deleted';EXCEPTION WHEN insufficient_privilege THEN NULL;END;
END $test$;
RESET ROLE;
ROLLBACK;
""")


    def test_monitoring_journal_sequence_scope_keyset_and_permissions(self):
        self.sql("""
BEGIN;
DO $test$ DECLARE w uuid:=gen_random_uuid(); w2 uuid:=gen_random_uuid(); c uuid:=gen_random_uuid(); a uuid:=gen_random_uuid(); e uuid:=gen_random_uuid(); seq bigint; BEGIN
 INSERT INTO workspaces(id,name) VALUES(w,'Timeline test'),(w2,'Foreign timeline');INSERT INTO connectors(workspace_id,id,data,version) VALUES(w,c,'{}',1);INSERT INTO assets(workspace_id,id,data,version) VALUES(w,a,jsonb_build_object('connector_id',c,'source_id',a::text),1);
 INSERT INTO monitoring_entry_sequences(workspace_id,asset_id,last_sequence) VALUES(w,a,1);
 BEGIN UPDATE monitoring_entry_sequences SET last_sequence=1 WHERE workspace_id=w;RAISE EXCEPTION 'sequence regressed';EXCEPTION WHEN check_violation THEN NULL;END;
 UPDATE monitoring_entry_sequences SET last_sequence=last_sequence+1 WHERE workspace_id=w RETURNING last_sequence INTO seq;IF seq<>2 THEN RAISE EXCEPTION 'sequence increment lost';END IF;
 INSERT INTO monitoring_entries(workspace_id,asset_id,id,sequence,recorded_at,data) VALUES(w,a,e,1,'2026-11-03 10:00:00+00',jsonb_build_object('id',e,'asset_id',a,'connector_id',c,'sequence',1,'site','Original site','entry_kind','profile_proposed'));
 e:=gen_random_uuid();INSERT INTO monitoring_entries(workspace_id,asset_id,id,sequence,recorded_at,data) VALUES(w,a,e,2,'2026-11-03 10:00:00+00',jsonb_build_object('id',e,'asset_id',a,'connector_id',c,'sequence',2,'site','Original site','entry_kind','profile_activated'));
 IF (SELECT (data->>'sequence')::bigint FROM monitoring_entries WHERE workspace_id=w AND asset_id=a ORDER BY sequence DESC LIMIT 1)<>2 THEN RAISE EXCEPTION 'tied clock lost ordering';END IF;
 IF (SELECT count(*) FROM monitoring_entries WHERE workspace_id=w AND asset_id=a AND sequence<2)<>1 THEN RAISE EXCEPTION 'sequence cursor wrong';END IF;
 IF EXISTS(SELECT 1 FROM monitoring_entries WHERE workspace_id=w AND data->>'site'='New site') THEN RAISE EXCEPTION 'original site lost';END IF;
 e:=gen_random_uuid();BEGIN INSERT INTO monitoring_entries(workspace_id,asset_id,id,sequence,recorded_at,data) VALUES(w2,a,e,3,now(),jsonb_build_object('id',e,'asset_id',a,'connector_id',c,'sequence',3,'entry_kind','detector_transition'));RAISE EXCEPTION 'journal crossed asset workspace';EXCEPTION WHEN foreign_key_violation THEN NULL;END;
 IF NOT EXISTS(SELECT 1 FROM pg_indexes WHERE indexname='monitoring_timeline_check') OR NOT EXISTS(SELECT 1 FROM pg_indexes WHERE indexname='monitoring_timeline_kind') THEN RAISE EXCEPTION 'filtered timeline indexes missing';END IF;
END $test$;
SET ROLE noc_schema_runtime;
DO $test$ BEGIN
 BEGIN UPDATE monitoring_entries SET data='{}';RAISE EXCEPTION 'journal rewritten';EXCEPTION WHEN insufficient_privilege THEN NULL;END;
 BEGIN DELETE FROM monitoring_entries;RAISE EXCEPTION 'journal deleted';EXCEPTION WHEN insufficient_privilege THEN NULL;END;
 BEGIN UPDATE monitoring_entry_sequences SET asset_id=asset_id;RAISE EXCEPTION 'counter boundary rewritten';EXCEPTION WHEN insufficient_privilege THEN NULL;END;
 BEGIN DELETE FROM monitoring_entry_sequences;RAISE EXCEPTION 'counter deleted';EXCEPTION WHEN insufficient_privilege THEN NULL;END;
END $test$;
RESET ROLE;ROLLBACK;
""")

    def test_evidence_checkpoint_identity_scope_capture_lock_and_append_only_grants(self):
        self.sql("""
BEGIN;
SELECT set_config('app.workspace_id','10000000-0000-4000-8000-000000000001',true);
DO $test$ DECLARE w uuid:='10000000-0000-4000-8000-000000000001';a uuid:=gen_random_uuid();e uuid:=gen_random_uuid();installation uuid;BEGIN
 SELECT id INTO installation FROM installation_identity WHERE singleton;
 IF installation IS NULL OR (SELECT count(*) FROM installation_identity)<>1 THEN RAISE EXCEPTION 'installation identity missing';END IF;
 INSERT INTO users(id,username,name,issuer,subject) VALUES(a,a::text,'Checkpoint owner','local',a::text);
 INSERT INTO memberships(user_id,workspace_id,role) VALUES(a,w,'admin');
 EXECUTE 'SET LOCAL ROLE noc_schema_runtime';
 IF NOT lock_evidence_capture(w,a) THEN RAISE EXCEPTION 'current admin cannot lock source';END IF;
 IF lock_evidence_capture(w,NULL) OR lock_evidence_capture('10000000-0000-4000-8000-000000000002',a) THEN RAISE EXCEPTION 'capture bypassed actor/workspace authority';END IF;
 INSERT INTO evidence_checkpoints(workspace_id,id,payload_hash,source_cursor,captured_at,data) VALUES(w,e,repeat('a',64),0,now(),jsonb_build_object('kind','noc.retention-source','payload_sha256',repeat('a',64),'payload',jsonb_build_object('capture_id',e,'workspace',jsonb_build_object('id',w))));
 BEGIN UPDATE evidence_checkpoints SET payload_hash=repeat('b',64);RAISE EXCEPTION 'runtime changed capture';EXCEPTION WHEN insufficient_privilege THEN NULL;END;
 BEGIN DELETE FROM evidence_checkpoints;RAISE EXCEPTION 'runtime removed source';EXCEPTION WHEN insufficient_privilege THEN NULL;END;
 BEGIN UPDATE installation_identity SET id=gen_random_uuid();RAISE EXCEPTION 'runtime changed installation identity';EXCEPTION WHEN insufficient_privilege THEN NULL;END;
 BEGIN INSERT INTO evidence_checkpoints(workspace_id,id,payload_hash,source_cursor,captured_at,data) VALUES(w,gen_random_uuid(),repeat('a',64),0,now(),'{}');RAISE EXCEPTION 'malformed capture shape accepted';EXCEPTION WHEN check_violation THEN NULL;END;
 EXECUTE 'RESET ROLE';
 UPDATE memberships SET sites='["limited"]' WHERE workspace_id=w AND user_id=a;
 EXECUTE 'SET LOCAL ROLE noc_schema_runtime';
 IF lock_evidence_capture(w,a) THEN RAISE EXCEPTION 'limited admin captured complete source';END IF;
END $test$;
ROLLBACK;
""")

    def test_retention_scope_identity_and_restricted_permissions(self):
        self.sql("""
BEGIN;
SELECT set_config('app.workspace_id','10000000-0000-4000-8000-000000000001',true);
SET LOCAL ROLE noc_schema_runtime;
DO $test$ DECLARE w uuid:='10000000-0000-4000-8000-000000000001';h uuid:=gen_random_uuid();p uuid:=gen_random_uuid();s uuid:=gen_random_uuid();BEGIN
 INSERT INTO retention_holds(workspace_id,id,data,version) VALUES(w,h,jsonb_build_object('target_kind','workspace','target_id',w,'state','active','reason','evidence','case_ref','CASE-1','placed_by',h,'version',1),1);
 BEGIN INSERT INTO retention_holds(workspace_id,id,data,version) VALUES(w,gen_random_uuid(),jsonb_build_object('target_kind','workspace','target_id','10000000-0000-4000-8000-000000000002','state','active'),1);RAISE EXCEPTION 'hold crossed workspace';EXCEPTION WHEN foreign_key_violation THEN NULL;END;
 BEGIN UPDATE retention_holds SET data=data||jsonb_build_object('reason','rewritten','version',2),version=2 WHERE id=h;RAISE EXCEPTION 'hold placement rewritten';EXCEPTION WHEN check_violation THEN NULL;END;
 INSERT INTO retention_policies(workspace_id,id,data,version) VALUES(w,p,jsonb_build_object('state','draft','version',1,'definition','{}'::jsonb,'definition_hash',repeat('a',64)),1);
 BEGIN UPDATE retention_policies SET data=data||jsonb_build_object('definition','{"inventory_payload_days":1}'::jsonb,'version',2),version=2 WHERE id=p;RAISE EXCEPTION 'retention definition changed';EXCEPTION WHEN check_violation THEN NULL;END;
 BEGIN DELETE FROM retention_holds;RAISE EXCEPTION 'runtime deleted hold';EXCEPTION WHEN insufficient_privilege THEN NULL;END;
 BEGIN UPDATE deletion_ledger SET data='{}';RAISE EXCEPTION 'runtime rewrote deletion ledger';EXCEPTION WHEN insufficient_privilege THEN NULL;END;
 BEGIN INSERT INTO deletion_ledger(workspace_id,id,run_id,sequence,data) VALUES(w,gen_random_uuid(),p,1,'{}');RAISE EXCEPTION 'runtime forged ledger';EXCEPTION WHEN insufficient_privilege THEN NULL;END;
 BEGIN UPDATE inventory_batches SET items='[]';RAISE EXCEPTION 'runtime directly compacted batches';EXCEPTION WHEN insufficient_privilege THEN NULL;END;
 INSERT INTO inventory_snapshots(workspace_id,id,connector_id,scope_hash,observed_at,expected_count) VALUES(w,s,'30000000-0000-4000-8000-000000000001','clock','2026-11-03T10:00:00Z',0);
 UPDATE inventory_snapshots SET state='abandoned',completed_at=now()-interval '10 years' WHERE workspace_id=w AND id=s;
 IF NOT EXISTS(SELECT 1 FROM inventory_snapshots WHERE id=s AND completed_at>now()-interval '1 minute') THEN RAISE EXCEPTION 'source/app clock accelerated completion expiry';END IF;
 BEGIN UPDATE inventory_snapshots SET completed_at=now()-interval '1 year' WHERE id=s;RAISE EXCEPTION 'terminal completion clock rewritten';EXCEPTION WHEN check_violation THEN NULL;END;
 BEGIN INSERT INTO inventory_snapshots(workspace_id,id,connector_id,scope_hash,observed_at,expected_count,state,completed_at) VALUES(w,gen_random_uuid(),'30000000-0000-4000-8000-000000000001','clock','2026-11-03T10:00:00Z',0,'completed',now()-interval '1 year');RAISE EXCEPTION 'runtime forged expired snapshot';EXCEPTION WHEN insufficient_privilege THEN NULL;END;
 IF authorize_retention_control(w,NULL,true) THEN RAISE EXCEPTION 'null retention actor authorized';END IF;
 BEGIN PERFORM execute_inventory_retention(w,NULL,p,1,'Independent execution');RAISE EXCEPTION 'null destructive actor authorized';EXCEPTION WHEN insufficient_privilege THEN NULL;END;
END $test$;
ROLLBACK;
""")

    def test_retention_execution_rechecks_holds_cohort_and_commits_ledger(self):
        self.sql("""
BEGIN;
SELECT set_config('app.workspace_id','10000000-0000-4000-8000-000000000001',true);
DO $test$ DECLARE w uuid:='10000000-0000-4000-8000-000000000001';c uuid:='30000000-0000-4000-8000-000000000001';
 a uuid:=gen_random_uuid();b uuid:=gen_random_uuid();p uuid:=gen_random_uuid();s uuid:=gen_random_uuid();r uuid:=gen_random_uuid();h uuid:=gen_random_uuid();manifest jsonb;def jsonb;out jsonb;
BEGIN
 INSERT INTO users(id,username,name,issuer,subject) VALUES(a,a::text,'Requester','local',a::text),(b,b::text,'Data owner','local',b::text);
 INSERT INTO memberships(user_id,workspace_id,role) VALUES(a,w,'admin'),(b,w,'admin');
 def:=jsonb_build_object('data_owner_id',b,'effective_at',now()-interval '1 minute','inventory_payload_days',1);
 INSERT INTO retention_policies(workspace_id,id,data,version) VALUES(w,p,jsonb_build_object('state','approved','version',2,'requester_id',a,'approved_by',b,'definition',def,'definition_hash',repeat('a',64)),2);
 INSERT INTO inventory_snapshots(workspace_id,id,connector_id,scope_hash,observed_at,expected_count,state,completed_at) VALUES(w,s,c,'scope','2026-11-03T10:00:00Z',1,'completed',now()-interval '2 days');
 INSERT INTO inventory_batches(workspace_id,snapshot_id,connector_id,batch_index,payload_hash,items) VALUES(w,s,c,0,'payload-proof','[{"source_asset_id":"sensitive-source","name":"sensitive-name"}]');
 manifest:=jsonb_build_object('created_at',now(),'expires_at',now()+interval '30 minutes','cutoff',now()-interval '1 day','snapshots',jsonb_build_array(jsonb_build_object('snapshot_id',s,'state','completed','batches',jsonb_build_array(jsonb_build_object('batch_index',0,'payload_hash','payload-proof','item_count',1)))));
 INSERT INTO retention_runs(workspace_id,id,data,version) VALUES(w,r,jsonb_build_object('state','approved','version',2,'requester_id',a,'approved_by',b,'policy_id',p,'policy_version',2,'manifest',manifest,'manifest_hash',repeat('b',64),'approved_hash',repeat('b',64)),2);
 INSERT INTO retention_holds(workspace_id,id,data,version) VALUES(w,h,jsonb_build_object('target_kind','inventory_snapshot','target_id',s,'state','release_requested','reason','Evidence preservation','version',1),1);
 EXECUTE 'SET LOCAL ROLE noc_schema_runtime';
 IF NOT authorize_retention_control(w,b,true) THEN RAISE EXCEPTION 'runtime cannot lock current authority';END IF;
 BEGIN PERFORM execute_inventory_retention(w,b,r,2,'Independent execution');RAISE EXCEPTION 'pending-release hold ignored';EXCEPTION WHEN serialization_failure THEN NULL;END;
 EXECUTE 'RESET ROLE';
 UPDATE retention_holds SET data=data||jsonb_build_object('state','released','version',2),version=2 WHERE workspace_id=w AND id=h;
 UPDATE memberships SET sites='["restricted"]' WHERE user_id=b AND workspace_id=w;
 EXECUTE 'SET LOCAL ROLE noc_schema_runtime';
 BEGIN PERFORM execute_inventory_retention(w,b,r,2,'Independent execution');RAISE EXCEPTION 'revoked scope approved cleanup';EXCEPTION WHEN insufficient_privilege THEN NULL;END;
 EXECUTE 'RESET ROLE';UPDATE memberships SET sites='[]' WHERE user_id=b AND workspace_id=w;
 UPDATE inventory_batches SET payload_hash='changed' WHERE workspace_id=w AND snapshot_id=s;
 EXECUTE 'SET LOCAL ROLE noc_schema_runtime';
 BEGIN PERFORM execute_inventory_retention(w,b,r,2,'Independent execution');RAISE EXCEPTION 'changed batch cohort ignored';EXCEPTION WHEN serialization_failure THEN NULL;END;
 EXECUTE 'RESET ROLE';UPDATE inventory_batches SET payload_hash='payload-proof' WHERE workspace_id=w AND snapshot_id=s;
 EXECUTE 'SET LOCAL ROLE noc_schema_runtime';
 out:=execute_inventory_retention(w,b,r,2,'Independent execution');
 IF out->>'state'<>'executed' OR (out->>'version')::integer<>3 THEN RAISE EXCEPTION 'cleanup not executed';END IF;
 IF NOT EXISTS(SELECT 1 FROM inventory_batches WHERE workspace_id=w AND snapshot_id=s AND items='[]' AND payload_hash='payload-proof' AND original_item_count=1 AND cleanup_run_id=r AND compacted_at IS NOT NULL) THEN RAISE EXCEPTION 'replay evidence/compaction missing';END IF;
 IF NOT EXISTS(SELECT 1 FROM deletion_ledger WHERE workspace_id=w AND run_id=r AND data->>'ledger_hash' ~ '^[a-f0-9]{64}$' AND (data->>'item_count')::integer=1) THEN RAISE EXCEPTION 'deletion ledger missing';END IF;
 BEGIN PERFORM execute_inventory_retention(w,b,r,2,'Independent execution');RAISE EXCEPTION 'cleanup executed twice';EXCEPTION WHEN serialization_failure THEN NULL;END;
END $test$;
ROLLBACK;
""")

    def test_monitoring_recovery_journal_requires_matching_receipt_evidence(self):
        self.sql("""
BEGIN;
DO $test$ DECLARE w uuid:=gen_random_uuid(); c uuid:=gen_random_uuid(); a uuid:=gen_random_uuid(); a2 uuid:=gen_random_uuid(); e uuid:=gen_random_uuid(); r uuid:=gen_random_uuid(); d jsonb; BEGIN
 INSERT INTO workspaces(id,name) VALUES(w,'Timeline receipt');INSERT INTO connectors(workspace_id,id,data,version) VALUES(w,c,'{}',1);
 INSERT INTO assets(workspace_id,id,data,version) VALUES(w,a,jsonb_build_object('connector_id',c,'source_id',a::text),1),(w,a2,jsonb_build_object('connector_id',c,'source_id',a2::text),1);
 d:=jsonb_build_object('id',e,'asset_id',a,'connector_id',c,'receipt_id',r,'sequence',1,'entry_kind','detector_transition');
 INSERT INTO monitoring_entries(workspace_id,asset_id,id,sequence,recorded_at,data) VALUES(w,a,e,1,now(),d);
 INSERT INTO observation_receipts(workspace_id,id,connector_id,source_observation_id,payload_hash,data) VALUES(w,r,c,r::text,'test',jsonb_build_object('asset_id',a));SET CONSTRAINTS ALL IMMEDIATE;
 r:=gen_random_uuid();INSERT INTO observation_receipts(workspace_id,id,connector_id,source_observation_id,payload_hash,data) VALUES(w,r,c,r::text,'test',jsonb_build_object('asset_id',a2));e:=gen_random_uuid();d:=d||jsonb_build_object('id',e,'receipt_id',r,'sequence',2);
 BEGIN INSERT INTO monitoring_entries(workspace_id,asset_id,id,sequence,recorded_at,data) VALUES(w,a,e,2,now(),d);RAISE EXCEPTION 'recovery referenced foreign device receipt';EXCEPTION WHEN foreign_key_violation THEN NULL;END;
END $test$;
ROLLBACK;
""")


    def test_recovery_quarantine_atomic_revocation_retry_and_activation_fence(self):
        self.sql("""
BEGIN;
INSERT INTO users(id,issuer,subject,username,name) VALUES('22000000-0000-4000-8000-000000000019','local','recovery-19','recovery-19','Recovery owner');
INSERT INTO memberships(user_id,workspace_id,role) VALUES('22000000-0000-4000-8000-000000000019','10000000-0000-4000-8000-000000000001','admin');
INSERT INTO sessions(token_hash,user_id,csrf,expires_at) VALUES('recovery-session','22000000-0000-4000-8000-000000000019','csrf',now()+interval '1 hour');
INSERT INTO oidc_states(state_hash,verifier,nonce,expires_at) VALUES('recovery-oidc','verifier','nonce',now()+interval '1 hour');
INSERT INTO connector_credentials(connector_id,workspace_id,token_hash) VALUES('30000000-0000-4000-8000-000000000001','10000000-0000-4000-8000-000000000001','retained-hash');
INSERT INTO event_receipts(workspace_id,id,connector_id,source_event_id,payload_hash,event,status) VALUES('10000000-0000-4000-8000-000000000001','44000000-0000-4000-8000-000000000019','30000000-0000-4000-8000-000000000001','recovery-job','hash','{}','accepted');
INSERT INTO jobs(workspace_id,id,receipt_id,state,owner,generation,lease_until) VALUES('10000000-0000-4000-8000-000000000001','45000000-0000-4000-8000-000000000019','44000000-0000-4000-8000-000000000019','leased','old-worker',8,now()+interval '1 hour');
INSERT INTO notifications(workspace_id,id,data,version) VALUES('10000000-0000-4000-8000-000000000002','46000000-0000-4000-8000-000000000019','{"root_id":"46000000-0000-4000-8000-000000000019","stage":0,"state":"dispatching","generation":7,"owner":"old-pager"}',1);
DO $test$ DECLARE iid uuid;r jsonb;again jsonb;BEGIN
 SELECT id INTO iid FROM installation_identity WHERE singleton;
 r:=quarantine_installation(iid,'10000000-0000-4000-8000-000000000001',repeat('a',64),'Isolated recovery test');
 IF r->>'state'<>'quarantined' OR (r->>'sessions_revoked')::int<>1 OR (r->>'oidc_states_revoked')::int<>1 OR (r->>'credentials_revoked')::int<>1 OR (r->>'jobs_fenced')::int<>1 THEN RAISE EXCEPTION 'incomplete quarantine receipt: %',r;END IF;
 IF EXISTS(SELECT 1 FROM sessions) OR EXISTS(SELECT 1 FROM oidc_states) OR EXISTS(SELECT 1 FROM connector_credentials WHERE active) OR EXISTS(SELECT 1 FROM workspaces WHERE state='active') THEN RAISE EXCEPTION 'restored authority survived quarantine';END IF;
 IF NOT EXISTS(SELECT 1 FROM jobs WHERE id='45000000-0000-4000-8000-000000000019' AND owner='' AND lease_until IS NULL AND generation=9 AND state='pending') THEN RAISE EXCEPTION 'lease not fenced';END IF;
 IF NOT EXISTS(SELECT 1 FROM notifications WHERE id='46000000-0000-4000-8000-000000000019' AND data->>'state'='cancelled' AND data->>'generation'='8' AND data->>'owner'='') THEN RAISE EXCEPTION 'foreign-workspace paging not fenced';END IF;
 again:=quarantine_installation(iid,'10000000-0000-4000-8000-000000000001',repeat('a',64),'Retry');
 IF again IS DISTINCT FROM r THEN RAISE EXCEPTION 'quarantine retry changed receipt';END IF;
 BEGIN PERFORM quarantine_installation(iid,'10000000-0000-4000-8000-000000000001',repeat('b',64),'Changed evidence');RAISE EXCEPTION 'changed evidence accepted';EXCEPTION WHEN serialization_failure THEN NULL;END;
 BEGIN UPDATE workspaces SET state='active' WHERE id='10000000-0000-4000-8000-000000000001';RAISE EXCEPTION 'activation escaped quarantine';EXCEPTION WHEN object_not_in_prerequisite_state THEN NULL;END;
 BEGIN INSERT INTO sessions(token_hash,user_id,csrf,expires_at) VALUES('new','22000000-0000-4000-8000-000000000019','csrf',now()+interval '1 hour');RAISE EXCEPTION 'sign-in escaped quarantine';EXCEPTION WHEN object_not_in_prerequisite_state THEN NULL;END;
 BEGIN INSERT INTO oidc_states(state_hash,verifier,nonce,expires_at) VALUES('new','verifier','nonce',now()+interval '1 hour');RAISE EXCEPTION 'OIDC escaped quarantine';EXCEPTION WHEN object_not_in_prerequisite_state THEN NULL;END;
 BEGIN UPDATE connector_credentials SET active=true;RAISE EXCEPTION 'credential recommission escaped quarantine';EXCEPTION WHEN object_not_in_prerequisite_state THEN NULL;END;
 BEGIN PERFORM transition_workspace('10000000-0000-4000-8000-000000000001',NULL,'active',2,'Bypass quarantine',730);RAISE EXCEPTION 'lifecycle escaped quarantine';EXCEPTION WHEN object_not_in_prerequisite_state THEN NULL;END;
END $test$;
SET LOCAL ROLE noc_schema_runtime;
DO $test$ BEGIN
 BEGIN PERFORM require_normal_installation();RAISE EXCEPTION 'runtime escaped fence';EXCEPTION WHEN object_not_in_prerequisite_state THEN NULL;END;
 BEGIN UPDATE installation_recovery SET state='normal';RAISE EXCEPTION 'runtime cleared fence';EXCEPTION WHEN insufficient_privilege THEN NULL;END;
 BEGIN PERFORM quarantine_installation((SELECT id FROM installation_identity),'10000000-0000-4000-8000-000000000001',repeat('a',64),'Runtime');RAISE EXCEPTION 'runtime entered owner quarantine';EXCEPTION WHEN insufficient_privilege THEN NULL;END;
END $test$;
ROLLBACK;
""")

    def test_recovery_quarantine_failure_rolls_back_entire_phase(self):
        self.sql("""
BEGIN;
INSERT INTO notifications(workspace_id,id,data,version) VALUES('10000000-0000-4000-8000-000000000001','46000000-0000-4000-8000-000000000029','{"root_id":"46000000-0000-4000-8000-000000000029","stage":0,"state":"dispatching","generation":"invalid"}',1);
DO $test$ DECLARE iid uuid;BEGIN
 SELECT id INTO iid FROM installation_identity;
 BEGIN PERFORM quarantine_installation(iid,'10000000-0000-4000-8000-000000000001',repeat('a',64),'Atomic rollback');RAISE EXCEPTION 'invalid generation accepted';EXCEPTION WHEN invalid_text_representation THEN NULL;END;
 IF NOT EXISTS(SELECT 1 FROM installation_recovery WHERE state='normal' AND receipt IS NULL) OR EXISTS(SELECT 1 FROM audit_records WHERE action='recovery.quarantined') OR NOT EXISTS(SELECT 1 FROM workspaces WHERE id='10000000-0000-4000-8000-000000000001' AND state='active') THEN RAISE EXCEPTION 'failed quarantine partially committed';END IF;
 BEGIN PERFORM quarantine_installation(gen_random_uuid(),'10000000-0000-4000-8000-000000000001',repeat('a',64),'Wrong installation');RAISE EXCEPTION 'wrong installation accepted';EXCEPTION WHEN check_violation THEN NULL;END;
END $test$;
ROLLBACK;
""")

    def test_recovery_revoked_memberships_retain_relations_and_lose_authority(self):
        self.sql("""
BEGIN;
INSERT INTO users(id,issuer,subject,username,name) VALUES('22000000-0000-4000-8000-000000000039','local','revoked-39','revoked-39','Revoked');
INSERT INTO memberships(user_id,workspace_id,role,active) VALUES('22000000-0000-4000-8000-000000000039','10000000-0000-4000-8000-000000000001','admin',false);
SELECT set_config('app.workspace_id','10000000-0000-4000-8000-000000000001',true);
DO $test$ BEGIN
 IF authorize_retention_control('10000000-0000-4000-8000-000000000001','22000000-0000-4000-8000-000000000039',true) THEN RAISE EXCEPTION 'revoked membership controls retention';END IF;
 IF lock_evidence_capture('10000000-0000-4000-8000-000000000001','22000000-0000-4000-8000-000000000039') THEN RAISE EXCEPTION 'revoked membership captured evidence';END IF;
 BEGIN PERFORM transition_workspace('10000000-0000-4000-8000-000000000001','22000000-0000-4000-8000-000000000039','suspended',1,'Revoked actor',730);RAISE EXCEPTION 'revoked actor controls lifecycle';EXCEPTION WHEN insufficient_privilege THEN NULL;END;
 IF NOT EXISTS(SELECT 1 FROM memberships WHERE user_id='22000000-0000-4000-8000-000000000039') THEN RAISE EXCEPTION 'revocation destroyed relation';END IF;
END $test$;
ROLLBACK;
""")

    def test_recovery_receipts_runtime_is_read_only(self):
        self.sql("""
SET ROLE noc_schema_runtime;
DO $test$ BEGIN
 BEGIN INSERT INTO recovery_access_receipts(workspace_id,id,recovery_id,checkpoint_hash,payload_hash,source,plan,receipt) VALUES(gen_random_uuid(),gen_random_uuid(),gen_random_uuid(),repeat('a',64),repeat('b',64),'{}','{}','{}');RAISE EXCEPTION 'runtime fabricated receipt';EXCEPTION WHEN insufficient_privilege THEN NULL;END;
 BEGIN UPDATE recovery_access_receipts SET receipt='{}';RAISE EXCEPTION 'runtime rewrote receipt';EXCEPTION WHEN insufficient_privilege THEN NULL;END;
 BEGIN DELETE FROM recovery_access_receipts;RAISE EXCEPTION 'runtime deleted receipt';EXCEPTION WHEN insufficient_privilege THEN NULL;END;
END $test$;
""")



    @staticmethod
    def recovery_evidence_fixture():
        # Trusted-owner SQL fixture tests the importer, not signature validity.
        # Go verifies actual signed artifacts; the live pgx test combines them.
        w = "10000000-0000-4000-8000-000000000001"
        c = "30000000-0000-4000-8000-000000000001"
        uid = "22000000-0000-4000-8000-000000000020"
        def ident(n): return f"82000000-0000-4000-8000-{n:012d}"
        now = datetime.now(timezone.utc)
        def stamp(d): return d.isoformat().replace("+00:00", "Z")
        at = stamp(now); old_at = stamp(now-timedelta(days=3))
        policy = {"id":ident(1),"version":4,"state":"approved","name":"Recovery retention","reason":"Independent retained review","created_at":old_at,"updated_at":at,"definition":{"data_owner_id":uid,"effective_at":old_at,"inventory_payload_days":1,"monitoring_evidence_days":730,"operational_evidence_days":730,"audit_days":1095,"backup_days":30},"requester_id":ident(9),"approved_by":uid}
        policy["definition_hash"] = hashlib.sha256(json.dumps(policy["definition"],sort_keys=True,separators=(",", ":")).encode()).hexdigest()
        snapshots = [{"snapshot_id":ident(10+i),"connector_id":c,"state":"completed","completed_at":old_at,"batches":[{"batch_index":0,"payload_hash":hashlib.sha256(f"original-{i}".encode()).hexdigest(),"item_count":1}]} for i in range(3)]
        manifest = {"operation":"inventory_payload_compaction","policy_id":ident(1),"policy_version":2,"policy_definition_hash":policy["definition_hash"],"created_at":at,"expires_at":stamp(now+timedelta(minutes=30)),"cutoff":stamp(now-timedelta(days=1)),"snapshots":snapshots,"batch_count":3,"item_count":3}
        mh = hashlib.sha256(json.dumps(manifest,sort_keys=True,separators=(",", ":")).encode()).hexdigest()
        run = {"id":ident(2),"version":3,"state":"executed","reason":"Original reviewed cleanup","requester_id":ident(9),"policy_id":ident(1),"policy_version":2,"manifest":manifest,"manifest_hash":mh,"approved_hash":mh,"approved_by":uid,"approved_at":at,"created_at":at,"updated_at":at,"executed_at":at,"execution_reason":"Original deletion","ledger_id":ident(3)}
        ledger = {"id":ident(3),"sequence":1,"run_id":ident(2),"manifest_hash":mh,"executed_by":uid,"executed_at":at,"batch_count":3,"item_count":3,"previous_hash":"","operation":"inventory_payload_compaction","execution_reason":"Original deletion"}
        ledger["ledger_hash"]=hashlib.sha256(f"1:{w}:{ident(2)}:{mh}:{uid}:".encode()).hexdigest()
        hold = {"id":ident(4),"version":4,"state":"active","target_kind":"workspace","target_id":w,"reason":"Current held metadata","case_ref":"LOCAL-20","placed_by":uid,"placed_at":at,"created_at":at,"updated_at":at}
        history = [{"id":ident(20+i),"sequence":i+1,"actor_id":uid,"actor":"Independent owner","action":action,"resource_id":resource,"resource_version":version,"recorded_at":at,"state":state} for i,(action,resource,version,state) in enumerate([("policy.approved",ident(1),4,"approved"),("run.executed",ident(2),3,"executed"),("hold.placed",ident(4),4,"active")])]
        payload = {"schema_version":1,"database_schema":20,"capture_id":ident(5),"captured_at":at,"captured_by":uid,"reason":"Current recovery proof","source_cursor":100,"workspace":{"id":w,"name":"Recovered domain","version":3,"state":"archived","archived_at":at,"retention_until":stamp(now+timedelta(days=730))},"members":[{"user_id":uid,"identity_hash":hashlib.sha256(b"local-owner").hexdigest(),"active":True,"role":"admin","sites":[]}],"credentials":[],"policies":[policy],"holds":[hold],"runs":[run],"history":history,"ledger":[ledger]}
        checkpoint = b"trusted-owner SQL importer fixture"
        digest = hashlib.sha256(checkpoint).hexdigest()
        def j(value): return "'"+json.dumps(value,separators=(",", ":")).replace("'", "''")+"'::jsonb"
        # Bind the actual persistent installation identity inside PostgreSQL.
        source = {"payload":payload,"payload_sha256":"a"*64,"envelope_sha256":digest,"key_id":"b"*64,"signed_at":at}
        policy_old = {**policy,"version":1,"state":"draft"};hold_old={**hold,"version":1}
        setup = f"""
BEGIN;
SELECT set_config('app.workspace_id','{w}',true);
INSERT INTO retention_policies(workspace_id,id,data,version) VALUES('{w}','{ident(1)}',{j(policy_old)},1);
INSERT INTO retention_holds(workspace_id,id,data,version) VALUES('{w}','{ident(4)}',{j(hold_old)},1);
INSERT INTO retention_runs(workspace_id,id,data,version) VALUES('{w}','{ident(2)}',{j(run)},3);
INSERT INTO inventory_snapshots(workspace_id,id,connector_id,scope_hash,observed_at,expected_count,state,completed_at) VALUES
 ('{w}','{ident(10)}','{c}','scope','{old_at}',1,'completed','{old_at}'),
 ('{w}','{ident(11)}','{c}','scope','{old_at}',1,'completed','{old_at}');
INSERT INTO inventory_batches(workspace_id,snapshot_id,connector_id,batch_index,payload_hash,items) VALUES('{w}','{ident(10)}','{c}',0,'{snapshots[0]['batches'][0]['payload_hash']}','[{{"name":"Expired private body"}}]');
INSERT INTO inventory_batches(workspace_id,snapshot_id,connector_id,batch_index,payload_hash,items,original_item_count,compacted_at,cleanup_run_id) VALUES('{w}','{ident(11)}','{c}',0,'{snapshots[1]['batches'][0]['payload_hash']}','[]',1,'{at}','{ident(2)}');
SELECT quarantine_installation((SELECT id FROM installation_identity),'{w}','{digest}','Isolated SQL recovery');
INSERT INTO recovery_access_receipts(workspace_id,id,recovery_id,checkpoint_hash,payload_hash,checkpoint,source,plan,receipt)
 SELECT '{w}','{ident(6)}',recovery_id,'{digest}',repeat('a',64),decode('{checkpoint.hex()}','hex'),jsonb_set({j(source)},'{{payload,installation_id}}',to_jsonb(installation_id::text)),'{{}}','{{"state":"access_reconciled","release_supported":false}}' FROM installation_recovery WHERE singleton;
"""
        return setup,w,ident,digest,j,payload

    def test_recovery_evidence_original_deletion_controls_chain_floor_and_retry(self):
        setup,w,ident,digest,j,payload = self.recovery_evidence_fixture()
        self.sql(setup + f"""
DO $test$ DECLARE r jsonb;again jsonb;BEGIN
 r:=apply_recovery_evidence('{w}','{ident(6)}','{digest}','Reapply protected proof');
 IF r->>'state'<>'evidence_reconciled' OR r->>'controls_imported'<>'2' OR r->>'batches_replayed'<>'1' OR r->>'batches_already_compacted'<>'1' OR r->>'batches_absent'<>'1' OR r->>'ledger_entries_imported'<>'1' OR r->>'history_entries_imported'<>'3' THEN RAISE EXCEPTION 'incomplete evidence receipt: %',r;END IF;
 IF NOT EXISTS(SELECT 1 FROM inventory_batches WHERE snapshot_id='{ident(10)}' AND items='[]' AND original_item_count=1 AND cleanup_run_id='{ident(2)}') THEN RAISE EXCEPTION 'historical body resurrected';END IF;
 IF NOT EXISTS(SELECT 1 FROM retention_policies WHERE id='{ident(1)}' AND version=4 AND data->>'state'='approved') OR NOT EXISTS(SELECT 1 FROM retention_holds WHERE id='{ident(4)}' AND version=4 AND data->>'state'='active') THEN RAISE EXCEPTION 'signed controls not restored';END IF;
 IF NOT EXISTS(SELECT 1 FROM deletion_ledger WHERE id='{ident(3)}' AND data={j(payload['ledger'][0])}) THEN RAISE EXCEPTION 'original hash chain replaced';END IF;
 IF NOT EXISTS(SELECT 1 FROM workspaces WHERE id='{w}' AND state='archived' AND retention_until>now()+interval '729 days') THEN RAISE EXCEPTION 'archived floor lost';END IF;
 IF NOT EXISTS(SELECT 1 FROM installation_recovery WHERE state='quarantined') THEN RAISE EXCEPTION 'partial recovery released';END IF;
 again:=apply_recovery_evidence('{w}','{ident(6)}','{digest}','Retry');IF again IS DISTINCT FROM r THEN RAISE EXCEPTION 'evidence retry changed receipt';END IF;
END $test$;
SET LOCAL ROLE noc_schema_runtime;
DO $test$ BEGIN
 IF recovery_retention_write_allowed('{w}','retention_holds','{ident(4)}',{j(payload['holds'][0])}) THEN RAISE EXCEPTION 'runtime escaped immutable trigger';END IF;
 BEGIN UPDATE recovery_evidence_receipts SET receipt='{{}}';RAISE EXCEPTION 'runtime rewrote recovery evidence';EXCEPTION WHEN insufficient_privilege THEN NULL;END;
 BEGIN PERFORM apply_recovery_evidence('{w}','{ident(6)}','{digest}','Runtime bypass');RAISE EXCEPTION 'runtime invoked importer';EXCEPTION WHEN insufficient_privilege THEN NULL;END;
END $test$;
ROLLBACK;
""")

    def test_recovery_evidence_changed_batch_rolls_back_import_and_compaction(self):
        setup,w,ident,digest,j,payload = self.recovery_evidence_fixture()
        self.sql(setup + f"""
UPDATE inventory_batches SET payload_hash=repeat('f',64) WHERE snapshot_id='{ident(10)}';
DO $test$ BEGIN
 BEGIN PERFORM apply_recovery_evidence('{w}','{ident(6)}','{digest}','Changed payload');RAISE EXCEPTION 'changed proof accepted';EXCEPTION WHEN serialization_failure THEN NULL;END;
 IF NOT EXISTS(SELECT 1 FROM retention_policies WHERE id='{ident(1)}' AND version=1) OR NOT EXISTS(SELECT 1 FROM retention_holds WHERE id='{ident(4)}' AND version=1) OR EXISTS(SELECT 1 FROM recovery_evidence_receipts) OR EXISTS(SELECT 1 FROM deletion_ledger WHERE id='{ident(3)}') OR EXISTS(SELECT 1 FROM retention_entries WHERE id='{ident(20)}') THEN RAISE EXCEPTION 'failed evidence application partially committed';END IF;
 IF NOT EXISTS(SELECT 1 FROM inventory_batches WHERE snapshot_id='{ident(10)}' AND jsonb_array_length(items)=1 AND compacted_at IS NULL) OR NOT EXISTS(SELECT 1 FROM installation_recovery WHERE state='quarantined') THEN RAISE EXCEPTION 'failed replay destroyed body or fence';END IF;
END $test$;
ROLLBACK;
""")

    def test_recovery_evidence_storage_history_identity_cannot_hide_gap(self):
        setup,w,ident,digest,j,payload = self.recovery_evidence_fixture()
        self.sql(setup + f"""
INSERT INTO retention_entries(workspace_id,id,sequence,data) VALUES('{w}','{ident(99)}',2,{j(payload['history'][0])});
DO $test$ BEGIN
 BEGIN PERFORM apply_recovery_evidence('{w}','{ident(6)}','{digest}','Corrupted history storage');RAISE EXCEPTION 'storage gap accepted';EXCEPTION WHEN serialization_failure THEN NULL;END;
 IF EXISTS(SELECT 1 FROM recovery_evidence_receipts) OR NOT EXISTS(SELECT 1 FROM inventory_batches WHERE snapshot_id='{ident(10)}' AND jsonb_array_length(items)=1) THEN RAISE EXCEPTION 'corrupt history reached compaction';END IF;
END $test$;
ROLLBACK;
""")



    def test_recovery_evidence_late_marker_failure_rolls_back_first_deletion(self):
        setup,w,ident,digest,j,payload = self.recovery_evidence_fixture()
        self.sql(setup + f"""
UPDATE inventory_batches SET compacted_at=compacted_at+interval '1 minute' WHERE snapshot_id='{ident(11)}';
DO $test$ BEGIN
 BEGIN PERFORM apply_recovery_evidence('{w}','{ident(6)}','{digest}','Late marker failure');RAISE EXCEPTION 'changed marker accepted';EXCEPTION WHEN serialization_failure THEN NULL;END;
 IF NOT EXISTS(SELECT 1 FROM inventory_batches WHERE snapshot_id='{ident(10)}' AND jsonb_array_length(items)=1 AND compacted_at IS NULL) OR NOT EXISTS(SELECT 1 FROM retention_policies WHERE id='{ident(1)}' AND version=1) OR EXISTS(SELECT 1 FROM recovery_evidence_receipts) THEN RAISE EXCEPTION 'late failure retained first deletion';END IF;
END $test$;
ROLLBACK;
""")

    def test_recovery_review_current_physical_controls_history_and_ledger(self):
        setup,w,ident,digest,j,payload = self.recovery_evidence_fixture()
        query = recovery_review_sql("ReviewControlsSQL").replace("$1", f"'{w}'::uuid").replace("$2", "p")
        self.sql(setup + f"""
SELECT apply_recovery_evidence('{w}','{ident(6)}','{digest}','Current control review');
ALTER TABLE retention_policies DISABLE TRIGGER USER;
ALTER TABLE retention_runs DISABLE TRIGGER USER;
ALTER TABLE retention_entries DISABLE TRIGGER USER;
ALTER TABLE deletion_ledger DISABLE TRIGGER USER;
DO $test$ DECLARE p jsonb:={j(payload)};BEGIN
 IF ({query}) THEN RAISE EXCEPTION 'exact reconciled controls differ';END IF;
 UPDATE retention_policies SET version=version+1 WHERE id='{ident(1)}';
 IF NOT ({query}) THEN RAISE EXCEPTION 'physical version drift hidden';END IF;
 UPDATE retention_policies SET version=version-1 WHERE id='{ident(1)}';
 UPDATE retention_entries SET data=data||'{{"unknown_unreviewed_field":true}}'::jsonb WHERE id='{ident(20)}';
 IF NOT ({query}) THEN RAISE EXCEPTION 'raw history addition hidden by projection';END IF;
 UPDATE retention_entries SET data=data-'unknown_unreviewed_field' WHERE id='{ident(20)}';
 DELETE FROM deletion_ledger WHERE id='{ident(3)}';
 IF NOT ({query}) THEN RAISE EXCEPTION 'missing original ledger hidden';END IF;
 INSERT INTO deletion_ledger(workspace_id,id,run_id,sequence,data) VALUES('{w}','{ident(3)}','{ident(2)}',1,{j(payload['ledger'][0])});
 IF ({query}) THEN RAISE EXCEPTION 'restored ledger rejected';END IF;
 INSERT INTO retention_runs(workspace_id,id,version,data) VALUES('{w}','{ident(80)}',3,{j(payload['runs'][0])}||jsonb_build_object('id','{ident(80)}'));
 p:=jsonb_set(p,'{{runs}}',p->'runs'||jsonb_build_array({j(payload['runs'][0])}||jsonb_build_object('id','{ident(80)}')));
 IF ({query}) THEN RAISE EXCEPTION 'second exact fixture run rejected';END IF;
 UPDATE deletion_ledger SET run_id='{ident(80)}' WHERE id='{ident(3)}';
 IF NOT ({query}) THEN RAISE EXCEPTION 'physical ledger run reference hidden by JSON';END IF;
 UPDATE deletion_ledger SET run_id='{ident(2)}' WHERE id='{ident(3)}';
 DELETE FROM retention_runs WHERE id='{ident(80)}';
 p:=jsonb_set(p,'{{runs}}',{j(payload['runs'])});
 p:=jsonb_set(p,'{{history}}','[]'::jsonb);
 IF NOT ({query}) THEN RAISE EXCEPTION 'extra target history hidden';END IF;
END $test$;
ROLLBACK;
""")

    def test_recovery_review_exact_original_compaction_markers_and_no_extra_deletions(self):
        setup,w,ident,digest,j,payload = self.recovery_evidence_fixture()
        query = recovery_review_sql("ReviewDeletionSQL").replace("$1", f"'{w}'::uuid").replace("$2", "p")
        self.sql(setup + f"""
SELECT apply_recovery_evidence('{w}','{ident(6)}','{digest}','Current deletion review');
ALTER TABLE inventory_batches DISABLE TRIGGER USER;
DO $test$ DECLARE p jsonb:={j(payload)};BEGIN
 IF ({query}) THEN RAISE EXCEPTION 'original replay/already/absent cohort rejected';END IF;
 UPDATE inventory_batches SET payload_hash=repeat('f',64) WHERE snapshot_id='{ident(10)}';
 IF NOT ({query}) THEN RAISE EXCEPTION 'changed hash hidden';END IF;
 UPDATE inventory_batches SET payload_hash='{payload['runs'][0]['manifest']['snapshots'][0]['batches'][0]['payload_hash']}' WHERE snapshot_id='{ident(10)}';
 UPDATE inventory_batches SET compacted_at=compacted_at+interval '1 minute' WHERE snapshot_id='{ident(11)}';
 IF NOT ({query}) THEN RAISE EXCEPTION 'changed original deletion clock hidden';END IF;
 UPDATE inventory_batches SET compacted_at=compacted_at-interval '1 minute' WHERE snapshot_id='{ident(11)}';
 INSERT INTO inventory_batches(workspace_id,snapshot_id,connector_id,batch_index,payload_hash,items,original_item_count,compacted_at,cleanup_run_id)
 VALUES('{w}','{ident(10)}','{payload['runs'][0]['manifest']['snapshots'][0]['connector_id']}',1,repeat('d',64),'[]',1,'{payload['runs'][0]['executed_at']}','{ident(2)}');
 IF NOT ({query}) THEN RAISE EXCEPTION 'extra uncaptured batch deletion hidden behind valid run';END IF;
 DELETE FROM inventory_batches WHERE snapshot_id='{ident(10)}' AND batch_index=1;
 IF ({query}) THEN RAISE EXCEPTION 'exact original deletion cohort not recovered';END IF;
END $test$;
ROLLBACK;
""")

    def test_recovery_review_global_authority_fence_query(self):
        query = recovery_review_sql("ReviewFenceSQL")
        # Execute the exact pgx query before and after a durable quarantine;
        # physical credential corruption must remain visible in the count.
        self.sql(f"""
BEGIN;
DO $test$ DECLARE s bigint;o bigint;c bigint;w bigint;j bigint;p bigint;BEGIN
 {query} INTO s,o,c,w,j,p;
 IF w<2 THEN RAISE EXCEPTION 'complete census omitted active workspace';END IF;
 PERFORM quarantine_installation((SELECT id FROM installation_identity),'10000000-0000-4000-8000-000000000001',repeat('a',64),'Complete fence query');
 {query} INTO s,o,c,w,j,p;
 IF s<>0 OR o<>0 OR c<>0 OR w<>0 OR j<>0 OR p<>0 THEN RAISE EXCEPTION 'global quarantine fence incomplete';END IF;
 ALTER TABLE connector_credentials DISABLE TRIGGER USER;
 INSERT INTO connector_credentials(workspace_id,connector_id,token_hash,active) VALUES('10000000-0000-4000-8000-000000000001','30000000-0000-4000-8000-000000000001','privileged-corruption',true);
 {query} INTO s,o,c,w,j,p;
 IF c<>1 THEN RAISE EXCEPTION 'credential reactivation hidden';END IF;
END $test$;
ROLLBACK;
""")


    def test_flow_records_budget_immutability_and_forced_workspace_policy(self):
        self.sql("""
BEGIN;
SELECT set_config('app.workspace_id','10000000-0000-4000-8000-000000000001',true);
SET LOCAL ROLE noc_schema_runtime;
INSERT INTO flow_records(workspace_id,connector_id,record_key,definition_hash,site,end_ms,received_at,data)
 VALUES('10000000-0000-4000-8000-000000000001','30000000-0000-4000-8000-000000000001',repeat('a',64),repeat('b',64),'Core',1,clock_timestamp(),'{}');
DO $test$ BEGIN
 BEGIN UPDATE flow_records SET site='Changed';RAISE EXCEPTION 'runtime changed immutable flow';EXCEPTION WHEN insufficient_privilege THEN NULL;END;
 BEGIN DELETE FROM flow_records;RAISE EXCEPTION 'runtime deleted retained flow';EXCEPTION WHEN insufficient_privilege THEN NULL;END;
 IF EXISTS(SELECT 1 FROM pg_class WHERE relname='flow_records' AND (NOT relrowsecurity OR NOT relforcerowsecurity)) THEN RAISE EXCEPTION 'flow table lacks forced RLS';END IF;
 IF NOT EXISTS(SELECT 1 FROM pg_policies WHERE schemaname='public' AND tablename='flow_records' AND policyname='workspace_boundary') THEN RAISE EXCEPTION 'flow workspace policy absent';END IF;
END $test$;
INSERT INTO flow_records(workspace_id,connector_id,record_key,definition_hash,site,end_ms,received_at,data)
 SELECT '10000000-0000-4000-8000-000000000001','30000000-0000-4000-8000-000000000001',lpad(i::text,64,'0'),repeat('b',64),'Core',1,clock_timestamp(),'{}'::jsonb FROM generate_series(1,4999) i;
DO $test$ BEGIN
 BEGIN
  INSERT INTO flow_records(workspace_id,connector_id,record_key,definition_hash,site,end_ms,received_at,data)
   VALUES('10000000-0000-4000-8000-000000000001','30000000-0000-4000-8000-000000000001',repeat('c',64),repeat('b',64),'Core',1,clock_timestamp(),'{}');
  RAISE EXCEPTION 'flow storage budget bypassed';
 EXCEPTION WHEN SQLSTATE '54000' THEN NULL;END;
 IF (SELECT count(*) FROM flow_records)<>5000 THEN RAISE EXCEPTION 'flow budget rejection changed census';END IF;
END $test$;
ROLLBACK;
""")


if __name__ == "__main__":
    unittest.main()
