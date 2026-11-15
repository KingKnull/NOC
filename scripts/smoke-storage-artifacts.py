"""Offline storage CLI trust/denial checks. OpenSSL signs labeled fixtures.

Ciphertext is a transport fixture. This script never invokes GnuPG encryption
or claims encrypted custody, a real archive, database restore or runtime release.
"""
import base64
import copy
from datetime import datetime, timedelta, timezone
import hashlib
import json
import os
from pathlib import Path
import subprocess
import tempfile

from smoke_support import current_database_schema, smoke_cli

ROOT = Path(__file__).resolve().parents[1]
CLI = smoke_cli()
CURRENT_SCHEMA = current_database_schema()
env = {k: v for k, v in os.environ.items() if not k.startswith("NOC_")}
checks = []
secret_values = []


def sha(raw):
    return hashlib.sha256(raw).hexdigest()


def run(*args, succeeds=True, contains=None):
    result = subprocess.run([str(CLI), *map(str, args)], env=env,
                            capture_output=True, text=True, timeout=20)
    assert (result.returncode == 0) == succeeds, result.stdout + result.stderr
    if contains:
        assert contains in result.stdout + result.stderr, result.stdout + result.stderr
    for secret in secret_values:
        assert secret not in result.stdout + result.stderr
    return result


with tempfile.TemporaryDirectory(prefix="noc-storage-smoke-") as temporary:
    root = Path(temporary)
    key, key_copy = root / "storage-key", root / "independent-key-copy"
    result = run("backup-keygen", "--output", key)
    key_id = result.stdout.strip().split("Key ID: ")[-1]
    assert len(key_id) == 64
    raw_key = key.read_bytes()
    assert len(raw_key) == 65 and key.stat().st_mode & 0o777 == 0o600
    secret_values.append(raw_key.decode().strip())
    key_copy.write_bytes(raw_key)
    key_copy.chmod(0o600)
    key.unlink()
    run("backup-key-info", "--storage-key", key_copy, contains=key_id)
    run("backup-keygen", "--output", key_copy, succeeds=False)
    assert key_copy.read_bytes() == raw_key
    key_copy.chmod(0o640)
    run("backup-key-info", "--storage-key", key_copy, succeeds=False, contains="private")
    key_copy.chmod(0o600)
    link = root / "linked-key"
    link.symlink_to(key_copy)
    run("backup-key-info", "--storage-key", link, succeeds=False)
    checks.append("random private keygen, independent copy/reload, overwrite/permission/symlink denial and stdout redaction")

    private, public = root / "signing-private.pem", root / "trusted-public.pem"
    run("bundle-keygen", "--private", private, "--public", public)
    der = subprocess.run(["openssl", "pkey", "-in", str(private), "-pubout", "-outform", "DER"],
                         capture_output=True, check=True, timeout=10).stdout
    assert der[:12] == bytes.fromhex("302a300506032b6570032100") and len(der) == 44
    signing_key_id = sha(der[12:])
    now = datetime.now(timezone.utc)
    at = now.isoformat()

    def sign(kind, payload):
        canonical = json.dumps(payload, sort_keys=True, separators=(",", ":")).encode()
        payload_sha = sha(canonical)
        message = f"noc/recovery-proof/v1\n{kind}\n{signing_key_id}\n{at}\n{payload_sha}".encode()
        input_path, signature_path = root / "signing-message", root / "signature"
        input_path.write_bytes(message)
        subprocess.run(["openssl", "pkeyutl", "-sign", "-rawin", "-inkey", str(private),
                        "-in", str(input_path), "-out", str(signature_path)],
                       capture_output=True, check=True, timeout=10)
        return json.dumps(dict(schema_version=1, kind=kind, key_id=signing_key_id,
                               signed_at=at, payload_sha256=payload_sha, payload=payload,
                               signature=base64.b64encode(signature_path.read_bytes()).decode()),
                          separators=(",", ":")).encode()

    uid = "10000000-0000-4000-8000-000000000001"
    archive = b"PGDMPsynthetic-archive-not-a-real-backup"
    cipher = b"NOC_TEST_ONLY_CIPHER_NOT_GPG:" + archive
    earlier = (now - timedelta(hours=1)).isoformat()
    backup_payload = dict(schema_version=1, kind="noc.logical-backup-source", id=uid,
                          installation_id=uid, database_schema=CURRENT_SCHEMA, database="synthetic", cluster_id="1",
                          postgresql_version=170000, wal_at_snapshot="0/A", started_at=earlier,
                          completed_at=earlier, captured_by="fixture", archive_sha256=sha(archive),
                          archive_size=len(archive), workspaces=[dict(id=uid, name="Synthetic", state="active",
                          version=1, archived_at="", retention_until="")], data=dict(schema_sha256=sha(b"schema"),
                          tables=[dict(name="workspaces", rows=1, sha256=sha(b"rows"))]))
    signed_backup = sign("noc.logical-backup-manifest", backup_payload)
    payload = dict(schema_version=1, kind="noc.encrypted-backup-source", id=uid, installation_id=uid,
                   database_schema=CURRENT_SCHEMA, backup_id=uid, backup_manifest_sha256=sha(signed_backup),
                   archive_sha256=sha(archive), archive_size=len(archive), ciphertext_sha256=sha(cipher),
                   ciphertext_size=len(cipher), encryption="openpgp-symmetric-aes256-mdc", storage_key_id=key_id,
                   protected_at=at, protected_by="fixture", reason="Synthetic CLI trust/denial fixture only")
    signed_storage = sign("noc.encrypted-backup-manifest", payload)
    (root / "backup-manifest.json").write_bytes(signed_backup)
    (root / "storage-source.json").write_text(json.dumps(payload))
    (root / "storage-manifest.json").write_bytes(signed_storage)
    (root / "database.dump.gpg").write_bytes(cipher)
    expected = sha(signed_storage)
    arguments = ["--directory", root, "--key", public, "--backup-key", public,
                 "--storage-key", key_copy, "--expected-sha256", expected]
    run("backup-storage-verify", *arguments, "--expected-backup-sha256", "0" * 64,
        succeeds=False, contains="original backup digest differs")
    checks.append("independent OpenSSL/Go Ed25519 envelope interoperability and extra original-digest denial before tools")
    envelope = json.loads(signed_storage)
    envelope["payload"]["archive_size"] += 1
    changed = json.dumps(envelope).encode()
    (root / "storage-manifest.json").write_bytes(changed)
    run("backup-storage-verify", "--directory", root, "--key", public, "--backup-key", public,
        "--storage-key", key_copy, "--expected-sha256", sha(changed), succeeds=False, contains="payload hash differs")
    (root / "storage-manifest.json").write_bytes(signed_storage)
    wrong_key = root / "wrong-key"
    run("backup-keygen", "--output", wrong_key)
    secret_values.append(wrong_key.read_text().strip())
    run("backup-storage-verify", "--directory", root, "--key", public, "--backup-key", public,
        "--storage-key", wrong_key, "--expected-sha256", expected,
        succeeds=False, contains="storage key/manifest/installation/archive binding differs")
    checks.append("signed payload tamper and wrong independently supplied storage key denied")
    (root / "database.dump.gpg").write_bytes(cipher + b"tamper")
    run("backup-storage-verify", *arguments, succeeds=False, contains="encrypted archive differs")
    recovered = root / "new-recovered"
    run("backup-decrypt", *arguments, "--output-directory", recovered,
        succeeds=False, contains="encrypted archive differs")
    assert not recovered.exists()
    existing = root / "existing"
    existing.mkdir()
    sentinel = existing / "sentinel"
    sentinel.write_text("keep")
    run("backup-decrypt", *arguments, "--output-directory", existing, succeeds=False)
    assert sentinel.read_text() == "keep"
    checks.append("changed ciphertext and existing recovery directory denied without plaintext publication")
    run("backup-storage-seal", "--directory", root, "--key", private, "--backup-key", public,
        "--storage-key", key_copy, "--expected-backup-sha256", "0" * 64,
        "--output", root / "new-storage-manifest.json", succeeds=False, contains="digest/key required")
    assert not (root / "new-storage-manifest.json").exists()
    checks.append("sealing requires independently expected original backup digest before ciphertext/key access")
    for command in ["backup-keygen", "backup-key-info", "backup-protect", "backup-storage-seal",
                    "backup-storage-verify", "backup-decrypt"]:
        run(command, "-h", contains="Usage")
        run(command, succeeds=False, contains="required")
        run(command, "unexpected", succeeds=False, contains="positional")
    checks.append("six command help/required argument/positional denial paths")
    for schema in sorted({21, CURRENT_SCHEMA - 1, CURRENT_SCHEMA + 1} - {CURRENT_SCHEMA}):
        changed = copy.deepcopy(payload)
        changed["database_schema"] = schema
        changed_raw = sign("noc.encrypted-backup-manifest", changed)
        (root / "storage-manifest.json").write_bytes(changed_raw)
        (root / "storage-source.json").write_text(json.dumps(changed))
        run("backup-storage-verify", "--directory", root, "--key", public,
            "--backup-key", public, "--storage-key", key_copy,
            "--expected-sha256", sha(changed_raw), succeeds=False,
            contains="invalid encrypted backup storage source")
        denied = root / f"schema-{schema}-denied.json"
        run("backup-storage-seal", "--directory", root, "--key", private,
            "--backup-key", public, "--storage-key", key_copy,
            "--expected-backup-sha256", sha(signed_backup), "--output", denied,
            succeeds=False, contains="invalid encrypted backup storage source")
        assert not denied.exists()
    checks.append("correctly signed obsolete/future storage schema denied before publication/tools")

print(json.dumps(dict(status="passed", checks=checks, fixture_signed_by="OpenSSL Ed25519",
                     database_schema=CURRENT_SCHEMA, cli_sha256=sha(CLI.read_bytes()),
                     genuine_encryption_executed=False, database_restore_executed=False,
                     release_supported=False), indent=2))
