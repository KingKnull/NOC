"""Offline smoke checks must fail when current schema inputs are incomplete."""

import importlib.util
import os
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch

ROOT = Path(__file__).resolve().parents[2]
SPEC = importlib.util.spec_from_file_location("smoke_support", ROOT / "scripts/smoke_support.py")
SUPPORT = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(SUPPORT)


class SmokeSchemaContract(unittest.TestCase):
    def fixture(self, directory):
        root = Path(directory)
        schema = root / "backend/internal/dbschema/schema.go"
        schema.parent.mkdir(parents=True)
        schema.write_text("package dbschema\nconst Current = 3\n")
        migrations = root / "backend/db/migrations"
        migrations.mkdir(parents=True)
        for version in range(1, 4):
            (migrations / f"{version:03d}_fixture.sql").write_text("-- synthetic\n")
        return root, schema, migrations

    def test_current_source_and_complete_set_are_required(self):
        with tempfile.TemporaryDirectory() as directory:
            root, schema, migrations = self.fixture(directory)
            self.assertEqual(SUPPORT.current_database_schema(root), 3)
            # Equal count/maximum cannot conceal a missing migration.
            (migrations / "001_fixture.sql").rename(migrations / "000_fixture.sql")
            with self.assertRaisesRegex(ValueError, "incomplete or unsupported"):
                SUPPORT.current_database_schema(root)
            (migrations / "000_fixture.sql").rename(migrations / "001_fixture.sql")
            (migrations / "004_future.sql").write_text("-- synthetic\n")
            with self.assertRaises(ValueError):
                SUPPORT.current_database_schema(root)

    def test_ambiguous_declaration_or_migration_fails_closed(self):
        with tempfile.TemporaryDirectory() as directory:
            root, schema, migrations = self.fixture(directory)
            for source in ("const Current = 3\nconst Current = 3\n", "const Current = 0\n", "const Current = 10001\n", "// const Current = 3\n"):
                with self.subTest(source=source):
                    schema.write_text(source)
                    with self.assertRaises(ValueError):
                        SUPPORT.current_database_schema(root)
            schema.write_text("const Current = 3\n")
            for name in ("03_duplicate.sql", "not_a_version.sql"):
                path = migrations / name
                path.write_text("-- synthetic\n")
                with self.assertRaises(ValueError):
                    SUPPORT.current_database_schema(root)
                path.unlink()

    def test_missing_source_and_migrations_cannot_pass(self):
        with tempfile.TemporaryDirectory() as directory:
            root, schema, migrations = self.fixture(directory)
            (migrations / "002_fixture.sql").unlink()
            with self.assertRaises(ValueError):
                SUPPORT.current_database_schema(root)
            schema.unlink()
            with self.assertRaises(OSError):
                SUPPORT.current_database_schema(root)

    def test_isolated_executable_selection_and_missing_prerequisite(self):
        with tempfile.TemporaryDirectory() as directory:
            path = Path(directory) / "synthetic-cli"
            path.write_text("#!/bin/sh\nexit 0\n")
            path.chmod(0o700)
            with patch.dict(os.environ, {"NOC_SMOKE_CLI": str(path)}):
                self.assertEqual(SUPPORT.smoke_cli(), path.resolve())
                path.chmod(0o600)
                with self.assertRaisesRegex(ValueError, "executable"):
                    SUPPORT.smoke_cli()
                path.unlink()
                with self.assertRaises(ValueError):
                    SUPPORT.smoke_cli()
