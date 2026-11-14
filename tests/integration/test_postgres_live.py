"""Live PostgreSQL RLS checks. Uses a disposable database and runtime role.

NOC_TEST_ADMIN_URL must be a postgres:// URI for a dedicated test server whose
admin can create databases/roles. No production database is modified.
"""
import os
from pathlib import Path
import subprocess
import unittest
from urllib.parse import urlsplit, urlunsplit, unquote, parse_qs
import uuid

import test_postgres_schema as schema
ROOT, PG_BIN = schema.ROOT, schema.PG_BIN


@unittest.skipUnless(os.environ.get("NOC_TEST_ADMIN_URL"), "NOC_TEST_ADMIN_URL not configured")
class LivePostgreSQL(schema.PostgreSQLSchema):
    __unittest_skip__ = False

    @classmethod
    def invoke(cls, dsn, statement):
        # Put the DSN in an environment variable, not process arguments/logs.
        parsed = urlsplit(dsn)
        env = {k: v for k, v in os.environ.items() if k not in {"PGDATABASE", "PGHOST", "PGHOSTADDR", "PGPORT", "PGUSER", "PGSERVICE", "PGSERVICEFILE"}}
        env.update(PGDATABASE=unquote(parsed.path.lstrip('/')), PGHOST=parsed.hostname,
                   PGPORT=str(parsed.port or 5432), PGUSER=unquote(parsed.username or ''))
        if parsed.password is not None:
            env['PGPASSWORD'] = unquote(parsed.password)
        for key, variable in {'sslmode':'PGSSLMODE', 'sslrootcert':'PGSSLROOTCERT', 'sslcert':'PGSSLCERT', 'sslkey':'PGSSLKEY', 'connect_timeout':'PGCONNECT_TIMEOUT'}.items():
            if key in parse_qs(parsed.query):
                env[variable] = parse_qs(parsed.query)[key][0]
        result = subprocess.run([str(PG_BIN / "psql"), "-X", "-v", "ON_ERROR_STOP=1"],
                                input=statement, env=env, text=True,
                                capture_output=True, timeout=30)
        if result.returncode:
            raise AssertionError("Live PostgreSQL statement failed: " + result.stderr)
        return result.stdout

    @classmethod
    def setUpClass(cls):
        cls.admin = os.environ["NOC_TEST_ADMIN_URL"]
        parsed = urlsplit(cls.admin)
        if parsed.scheme not in ("postgres", "postgresql"):
            raise ValueError("NOC_TEST_ADMIN_URL must be a postgres:// URI")
        cls.name = "noc_test_" + uuid.uuid4().hex[:12]
        cls.role = cls.name + "_runtime"
        cls.dsn = urlunsplit(parsed._replace(path="/" + cls.name))
        cls.invoke(cls.admin, 'CREATE DATABASE "' + cls.name + '";')
        cls.invoke(cls.admin, 'CREATE ROLE "' + cls.role + '" NOSUPERUSER NOBYPASSRLS;')
        cls.sql("\n".join(p.read_text() for p in sorted((ROOT / "backend/db/migrations").glob("*.sql"))))
        cls.sql("""
INSERT INTO workspaces(id,name) VALUES
 ('10000000-0000-4000-8000-000000000001','Core'),('10000000-0000-4000-8000-000000000002','Other');
INSERT INTO connectors(workspace_id,id,data,version) VALUES
 ('10000000-0000-4000-8000-000000000001','30000000-0000-4000-8000-000000000001','{"name":"Core source"}',1),
 ('10000000-0000-4000-8000-000000000002','30000000-0000-4000-8000-000000000002','{"name":"Other source"}',1);
INSERT INTO audit_records(workspace_id,id,actor,action,resource_id) VALUES
 ('10000000-0000-4000-8000-000000000001','40000000-0000-4000-8000-000000000001','test','verify','schema');
""")
        cls.sql((ROOT / "backend/db/runtime_grants.sql").read_text().replace("NOC_RUNTIME_ROLE", '"'+cls.role+'"'))

    @classmethod
    def sql(cls, statement):
        return cls.invoke(cls.dsn, statement.replace("noc_schema_runtime", '"'+cls.role+'"'))

    @classmethod
    def tearDownClass(cls):
        cls.invoke(cls.admin, 'DROP DATABASE "'+cls.name+'" WITH (FORCE); DROP ROLE "'+cls.role+'";')

    def test_rls_default_deny_and_workspace_scope_survive_reopen(self):
        # Execute the same assertions as the standalone catalog suite, with
        # postmaster row filtering enabled. Bypass its explicit skip wrapper.
        schema.PostgreSQLSchema.test_rls_default_deny_and_workspace_scope_survive_reopen.__wrapped__(self)
