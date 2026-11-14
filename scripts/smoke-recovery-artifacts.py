"""Offline CLI signing/denial smoke. Does not claim live backup/census capture."""
import hashlib
import json
import os
from pathlib import Path
import subprocess
import tempfile
from datetime import datetime, timezone

ROOT = Path(__file__).resolve().parents[1]
CLI = ROOT / "bin/nocctl"
checks = []
env = {k: v for k, v in os.environ.items() if not k.startswith("NOC_")}


def run(*args, succeeds=True, contains=None):
    result = subprocess.run([str(CLI), *map(str, args)], env=env,
                            text=True, capture_output=True, timeout=20)
    assert (result.returncode == 0) == succeeds, result.stdout + result.stderr
    if contains:
        assert contains in result.stdout + result.stderr, result.stdout + result.stderr
    return result


with tempfile.TemporaryDirectory(prefix="noc-recovery-smoke-") as temporary:
    root = Path(temporary)
    private, public = root / "private.pem", root / "public.pem"
    run("bundle-keygen", "--private", private, "--public", public)
    assert private.stat().st_mode & 0o777 == 0o600
    checks.append("independent local Ed25519 keygen/private mode")
    source = root / "installation-source.json"
    signed = root / "installation-manifest.json"
    at = datetime.now(timezone.utc).isoformat()
    uid = "10000000-0000-4000-8000-000000000001"
    h = hashlib.sha256(b"synthetic binding for signing smoke").hexdigest()
    payload = dict(schema_version=1, kind="noc.installation-recovery-source", id=uid,
                   installation_id=uid, database_schema=21, captured_at=at,
                   captured_by="offline-smoke", reason="Synthetic signing smoke only",
                   workspaces=[dict(id=uid, name="Synthetic", state="active", version=1,
                                    archived_at="", retention_until="", checkpoint_sha256=h,
                                    payload_sha256=h, capture_id=uid, captured_at=at,
                                    checkpoint_key_id=h, source_cursor=1)])
    source.write_text(json.dumps(payload))
    run("installation-seal", "--source", source, "--key", private, "--output", signed)
    assert signed.stat().st_mode & 0o777 == 0o600
    expected = hashlib.sha256(signed.read_bytes()).hexdigest()
    run("installation-verify", "--manifest", signed, "--key", public,
        "--expected-sha256", expected, contains="release remains unsupported")
    checks.append("synthetic installation seal/independent digest verification/private publication")
    before = signed.read_bytes()
    run("installation-seal", "--source", source, "--key", private,
        "--output", signed, succeeds=False)
    assert signed.read_bytes() == before
    checks.append("artifact overwrite refusal")
    run("installation-verify", "--manifest", signed, "--key", public,
        "--expected-sha256", "0" * 64, succeeds=False, contains="digest")
    checks.append("independently wrong digest denied")
    envelope = json.loads(before)
    envelope["payload"]["workspaces"][0]["version"] = 2
    signed.write_text(json.dumps(envelope))
    run("installation-verify", "--manifest", signed, "--key", public,
        "--expected-sha256", hashlib.sha256(signed.read_bytes()).hexdigest(),
        succeeds=False, contains="payload hash differs")
    checks.append("changed signed payload denied even with changed expected envelope digest")
    commands = ["backup-capture", "backup-seal", "backup-verify", "restore-check",
                "installation-capture", "installation-seal", "installation-verify"]
    for command in commands:
        run(command, "-h", contains="Usage")
        run(command, succeeds=False, contains="required")
        run(command, "--directory", root, "unexpected", succeeds=False,
            contains="positional")
    checks.append("seven command help/required argument/positional denial paths")
    source.write_text('{"schema_version":1,' + json.dumps(payload)[1:])
    run("installation-seal", "--source", source, "--key", private,
        "--output", root / "ambiguous.json", succeeds=False, contains="duplicate")
    assert not (root / "ambiguous.json").exists()
    checks.append("ambiguous duplicate-key source denied without artifact publication")

print(json.dumps({"status": "passed", "checks": checks,
                  "database_capture_executed": False, "restore_executed": False,
                  "release_supported": False}, indent=2))
