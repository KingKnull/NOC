"""Actual additive 029->030 SQL upgrade; installed RLS is verified separately."""
import os
from pathlib import Path
import subprocess
import tempfile
import unittest

ROOT = Path(__file__).resolve().parents[2]
PG_BIN = Path(os.environ.get("NOC_PG_BIN", "/usr/lib/postgresql/17/bin"))


@unittest.skipUnless((PG_BIN / "postgres").exists() and os.geteuid() != 0,
                     "PostgreSQL17 and a non-root user required")
class SentinelFIMUpgrade(unittest.TestCase):
    def test_existing_state_and_capture_authority_survive_029_to_030_and_replay(self):
        with tempfile.TemporaryDirectory(prefix="noc-fim-upgrade-") as directory:
            data = Path(directory) / "data"
            init = subprocess.run([str(PG_BIN / "initdb"), "-D", str(data),
                                   "--no-locale", "--encoding=UTF8", "--auth=reject"],
                                  capture_output=True, text=True, timeout=30)
            self.assertEqual(init.returncode, 0, init.stderr)
            prior = "\n".join(p.read_text() for p in sorted((ROOT / "backend/db/migrations").glob("*.sql"))
                              if int(p.name.split("_", 1)[0]) <= 29)
            migration = (ROOT / "backend/db/migrations/030_sentinel_file_integrity.sql").read_text()
            sql = prior + "\n\n" + """
BEGIN;
INSERT INTO workspaces(id,name) VALUES('10000000-0000-4000-8000-000000000001','Explicit upgrade fixture');
INSERT INTO telemetry_admission_buckets VALUES
 ('10000000-0000-4000-8000-000000000001','workspace',repeat('a',64),1234567,7654321,'2026-11-14T12:00:00Z');
CREATE TEMP TABLE preserved_budgets AS SELECT * FROM telemetry_admission_buckets;
CREATE TEMP TABLE preserved_workspaces AS SELECT * FROM workspaces;
CREATE TEMP TABLE preserved_capture_function AS SELECT pg_get_functiondef('sentinel_capture_authorized(uuid,uuid,text,timestamptz)'::regprocedure) AS definition;
""" + migration + "\n" + migration + "\n" + """
DO $test$ DECLARE definition text; name text; BEGIN
 IF EXISTS(SELECT * FROM preserved_budgets EXCEPT SELECT * FROM telemetry_admission_buckets)
  OR EXISTS(SELECT * FROM telemetry_admission_buckets EXCEPT SELECT * FROM preserved_budgets)
  OR EXISTS(SELECT * FROM preserved_workspaces EXCEPT SELECT * FROM workspaces)
  OR EXISTS(SELECT * FROM workspaces EXCEPT SELECT * FROM preserved_workspaces)
 THEN RAISE EXCEPTION 'upgrade changed existing operational state'; END IF;
 IF (SELECT p.definition FROM preserved_capture_function p) IS DISTINCT FROM pg_get_functiondef('sentinel_capture_authorized(uuid,uuid,text,timestamptz)'::regprocedure)
 THEN RAISE EXCEPTION 'upgrade changed historical capture authority'; END IF;
 IF (SELECT array_agg(version ORDER BY version) FROM schema_migrations) IS DISTINCT FROM ARRAY(SELECT generate_series(1,30))
 THEN RAISE EXCEPTION 'complete upgrade ledger differs'; END IF;
 FOREACH name IN ARRAY ARRAY['quarantine_installation(uuid,uuid,text,text)','apply_recovery_evidence(uuid,uuid,text,text)'] LOOP
  definition := pg_get_functiondef(name::regprocedure);
  IF position('generate_series(1,30)' IN definition)=0 OR position('generate_series(1,29)' IN definition)>0
  THEN RAISE EXCEPTION 'current recovery guard not advanced'; END IF;
 END LOOP;
 FOREACH name IN ARRAY ARRAY['sentinel_records','sentinel_software_snapshots','sentinel_software_publications','sentinel_fim_snapshots','sentinel_fim_baselines'] LOOP
  IF NOT EXISTS(SELECT 1 FROM pg_class WHERE oid=name::regclass AND relrowsecurity AND relforcerowsecurity)
  THEN RAISE EXCEPTION 'FIM/typed RLS missing'; END IF;
 END LOOP;
END $test$;
ROLLBACK;
"""
            result = subprocess.run([str(PG_BIN / "postgres"), "--single", "-j", "-D", str(data), "postgres"],
                                    input=sql + "\n\n", text=True, capture_output=True, timeout=30)
            self.assertEqual(result.returncode, 0, result.stderr)
            self.assertNotIn("ERROR:", result.stderr)
            self.assertNotIn("FATAL:", result.stderr)
