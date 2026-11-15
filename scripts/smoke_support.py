"""Source-bound schema and executable selection for offline CLI smoke checks."""

import os
from pathlib import Path
import re

ROOT = Path(__file__).resolve().parents[1]


def current_database_schema(root=ROOT):
    """Require the declaration and complete migration set to agree."""
    source = (root / "backend/internal/dbschema/schema.go").read_text()
    declarations = re.findall(r"^const Current = ([1-9][0-9]*)$", source, re.MULTILINE)
    if len(declarations) != 1 or not 1 <= int(declarations[0]) <= 10000:
        raise ValueError("current database schema contract unavailable")
    current = int(declarations[0])
    versions = []
    for path in (root / "backend/db/migrations").glob("*.sql"):
        match = re.fullmatch(r"([0-9]+)_[A-Za-z0-9_]+\.sql", path.name)
        if match is None:
            raise ValueError("invalid migration filename")
        versions.append(int(match[1]))
    if sorted(versions) != list(range(1, current + 1)):
        raise ValueError("current database migration set incomplete or unsupported")
    return current


def smoke_cli(root=ROOT):
    """Allow an isolated current build without replacing the default binary."""
    path = Path(os.environ.get("NOC_SMOKE_CLI", root / "bin/nocctl")).resolve()
    if not path.is_file() or not os.access(path, os.X_OK):
        raise ValueError("build nocctl or set NOC_SMOKE_CLI to an executable")
    return path
