"""Actual standalone PostgreSQL030->031->032 upgrade and recovery guards.

Live pooled RLS, concurrency, HTTP and restore checks run separately; standalone
PostgreSQL bypasses row filtering and cannot qualify those boundaries.
"""
import os
from pathlib import Path
import subprocess
import tempfile
import unittest

ROOT = Path(__file__).resolve().parents[2]
PG = Path(os.environ.get("NOC_PG_BIN", "/usr/lib/postgresql/17/bin"))


@unittest.skipUnless((PG / "postgres").exists() and os.geteuid() != 0,
                     "PostgreSQL17 and an ordinary non-root user required")
class TopologySchemaUpgrade(unittest.TestCase):
    def test_030_to_031_replay_preserves_existing_rows_and_exact_recovery_ledger(self):
        with tempfile.TemporaryDirectory(prefix="noc-topology-upgrade-") as directory:
            data = Path(directory) / "data"
            result = subprocess.run([str(PG / "initdb"), "-D", str(data), "--no-locale",
                                     "--encoding=UTF8", "--auth=reject"], capture_output=True, text=True, timeout=30)
            self.assertEqual(result.returncode, 0, result.stderr)

            def sql(statement):
                result = subprocess.run([str(PG / "postgres"), "--single", "-j", "-D", str(data), "postgres"],
                                        input=statement + "\n\n", capture_output=True, text=True, timeout=30)
                self.assertEqual(result.returncode, 0, result.stderr)
                self.assertNotIn("ERROR:", result.stderr, result.stderr + result.stdout)
                self.assertNotIn("FATAL:", result.stderr, result.stderr + result.stdout)

            sql("\n".join(p.read_text() for p in sorted((ROOT / "backend/db/migrations").glob("*.sql"))
                          if int(p.name.split("_", 1)[0]) <= 30))
            sql("""
INSERT INTO workspaces(id,name) VALUES('10000000-0000-4000-8000-000000000031','Additive upgrade fixture');
INSERT INTO connectors(workspace_id,id,data,version) VALUES('10000000-0000-4000-8000-000000000031','30000000-0000-4000-8000-000000000031','{"state":"awaiting_events","retained":"original source","nested":{"unknown":true}}',7);
INSERT INTO assets(workspace_id,id,data,version) VALUES('10000000-0000-4000-8000-000000000031','50000000-0000-4000-8000-000000000031','{"connector_id":"30000000-0000-4000-8000-000000000031","source_id":"original-device","site":"Core","retained":"original asset"}',11);
""")
            migration = (ROOT / "backend/db/migrations/031_topology_neighbor_evidence.sql").read_text()
            sql(migration)
            sql(migration)
            sql("""
DO $test$ DECLARE f text; t text; BEGIN
 IF (SELECT coalesce(array_agg(version ORDER BY version),'{}'::integer[]) FROM schema_migrations) IS DISTINCT FROM ARRAY(SELECT generate_series(1,31)) THEN RAISE EXCEPTION 'upgrade migration ledger differs';END IF;
 IF NOT EXISTS(SELECT 1 FROM connectors WHERE version=7 AND data='{"state":"awaiting_events","retained":"original source","nested":{"unknown":true}}'::jsonb)
  OR NOT EXISTS(SELECT 1 FROM assets WHERE version=11 AND data->>'retained'='original asset' AND data->>'source_id'='original-device') THEN RAISE EXCEPTION 'upgrade rewrote retained device/source data';END IF;
 FOREACH t IN ARRAY ARRAY['topology_neighbor_batches','topology_neighbor_links','topology_graph_generations'] LOOP
  IF NOT EXISTS(SELECT 1 FROM pg_class WHERE oid=t::regclass AND relrowsecurity AND relforcerowsecurity AND relkind='r') THEN RAISE EXCEPTION 'topology RLS/storage contract differs';END IF;
 END LOOP;
 FOREACH t IN ARRAY ARRAY['quarantine_installation(uuid,uuid,text,text)','apply_recovery_evidence(uuid,uuid,text,text)'] LOOP
  f:=pg_get_functiondef(t::regprocedure);
  IF position('generate_series(1,31)' IN f)=0 OR position('max(version) FROM public.schema_migrations)<>31' IN f)=0 OR position('count(*) FROM public.schema_migrations)<>31' IN f)=0 THEN RAISE EXCEPTION 'current recovery ledger guard not bridged';END IF;
 END LOOP;
END $test$;
BEGIN;
UPDATE schema_migrations SET version=0 WHERE version=1;
DO $test$ BEGIN
 BEGIN PERFORM quarantine_installation((SELECT id FROM installation_identity WHERE singleton),'10000000-0000-4000-8000-000000000031',repeat('a',64),'Reject exact migration gap');RAISE EXCEPTION 'gap hidden by count/max accepted';EXCEPTION WHEN check_violation THEN NULL;END;
 IF (SELECT state FROM installation_recovery WHERE singleton)<>'normal' THEN RAISE EXCEPTION 'unsupported ledger mutated quarantine';END IF;
END $test$;
ROLLBACK;
""")
            governance = (ROOT / "backend/db/migrations/032_topology_recovery_governance.sql").read_text()
            sql(governance)
            sql(governance)
            sql("""
DO $test$ DECLARE f text; t text; BEGIN
 IF (SELECT coalesce(array_agg(version ORDER BY version),'{}'::integer[]) FROM schema_migrations) IS DISTINCT FROM ARRAY(SELECT generate_series(1,32)) THEN RAISE EXCEPTION 'governance upgrade migration ledger differs';END IF;
 IF NOT EXISTS(SELECT 1 FROM connectors WHERE version=7 AND data='{"state":"awaiting_events","retained":"original source","nested":{"unknown":true}}'::jsonb)
  OR NOT EXISTS(SELECT 1 FROM assets WHERE version=11 AND data->>'retained'='original asset' AND data->>'source_id'='original-device') THEN RAISE EXCEPTION 'governance upgrade rewrote retained device/source data';END IF;
 FOREACH t IN ARRAY ARRAY['quarantine_installation(uuid,uuid,text,text)','apply_recovery_evidence(uuid,uuid,text,text)'] LOOP
  f:=pg_get_functiondef(t::regprocedure);
  IF position('generate_series(1,32)' IN f)=0 OR position('max(version) FROM public.schema_migrations)<>32' IN f)=0 OR position('count(*) FROM public.schema_migrations)<>32' IN f)=0 THEN RAISE EXCEPTION 'governance recovery ledger guard not bridged';END IF;
 END LOOP;
 f:=pg_get_functiondef('apply_recovery_evidence(uuid,uuid,text,text)'::regprocedure);
 IF position('apply_recovery_topology(target,a.id,stamp)' IN f)=0 OR position('result:=result||topology_result' IN f)=0 THEN RAISE EXCEPTION 'governance importer not atomic with evidence receipt';END IF;
 IF position('recovery_topology_write_allowed' IN pg_get_functiondef('protect_connector_topology_profiles()'::regprocedure))=0 THEN RAISE EXCEPTION 'governance write fence missing';END IF;
 IF EXISTS(SELECT 1 FROM pg_proc p CROSS JOIN LATERAL aclexplode(coalesce(p.proacl,acldefault('f',p.proowner))) a WHERE p.oid='apply_recovery_topology(uuid,uuid,timestamptz)'::regprocedure AND a.grantee=0 AND a.privilege_type='EXECUTE') THEN RAISE EXCEPTION 'owner-only governance importer granted publicly';END IF;
END $test$;
BEGIN;
UPDATE schema_migrations SET version=0 WHERE version=1;
DO $test$ BEGIN
 BEGIN PERFORM quarantine_installation((SELECT id FROM installation_identity WHERE singleton),'10000000-0000-4000-8000-000000000031',repeat('a',64),'Reject current governance migration gap');RAISE EXCEPTION 'current gap hidden by count/max accepted';EXCEPTION WHEN check_violation THEN NULL;END;
 IF (SELECT state FROM installation_recovery WHERE singleton)<>'normal' THEN RAISE EXCEPTION 'current unsupported ledger mutated quarantine';END IF;
END $test$;
ROLLBACK;
""")


if __name__ == "__main__":
    unittest.main()
