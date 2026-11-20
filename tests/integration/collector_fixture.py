"""Current-contract unit fixtures; never upgrade installed qualification evidence."""
import copy
import json
from pathlib import Path


def current_contract_fixture(path: Path, schema: int) -> dict:
    fixture = json.loads(path.read_text())
    if 'SYNTHETIC' not in fixture.get('scope', ''):
        raise ValueError('Only explicitly synthetic unit fixtures may adapt to the current schema')
    fixture = copy.deepcopy(fixture)
    # Keep the captured Go normalization/hash/clock data unchanged. The database
    # declaration is generated test input, not an executed PostgreSQL result.
    database = fixture['stages'][1]['detail']
    database['schema_version'] = schema
    database['schema_versions'] = list(range(1, schema + 1))
    return fixture
