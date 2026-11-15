"""Offline signed review CLI interoperability and denial checks.

OpenSSL independently signs metadata fixtures under separate origin keys. No
database inspection, encryption, protected custody or restore is performed.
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


def sha(raw):
    return hashlib.sha256(raw).hexdigest()


def canonical(value):
    return json.dumps(value, sort_keys=True, separators=(",", ":")).encode()


def run(*args, succeeds=True, contains=None):
    result = subprocess.run([str(CLI), *map(str, args)], env=env,
                            capture_output=True, text=True, timeout=20)
    assert (result.returncode == 0) == succeeds, result.stdout + result.stderr
    if contains:
        assert contains in result.stdout + result.stderr, result.stdout + result.stderr
    return result


with tempfile.TemporaryDirectory(prefix="noc-review-smoke-") as temporary:
    root = Path(temporary)
    keys = {}
    for name in ("backup", "installation", "restore", "storage", "checkpoint", "preservation", "preservation-restore", "review"):
        private, public = root / f"{name}-private.pem", root / f"{name}-public.pem"
        run("bundle-keygen", "--private", private, "--public", public)
        der = subprocess.run(["openssl", "pkey", "-in", str(private), "-pubout", "-outform", "DER"],
                             capture_output=True, check=True, timeout=10).stdout
        assert der[:12] == bytes.fromhex("302a300506032b6570032100") and len(der) == 44
        keys[name] = (private, public, sha(der[12:]))
    now = datetime.now(timezone.utc)
    at, earlier = now.isoformat(), (now - timedelta(hours=1)).isoformat()

    def ident(number):
        return f"10000000-0000-4000-8000-{number:012d}"

    def sign(kind, payload, signer):
        private, _, key_id = keys[signer]
        payload_sha = sha(canonical(payload))
        domain = "noc/evidence-checkpoint/v1" if kind == "noc.retention-checkpoint" else "noc/recovery-proof/v1"
        message = f"{domain}\n{kind}\n{key_id}\n{at}\n{payload_sha}".encode()
        message_path, signature_path = root / "message", root / "signature"
        message_path.write_bytes(message)
        subprocess.run(["openssl", "pkeyutl", "-sign", "-rawin", "-inkey", str(private),
                        "-in", str(message_path), "-out", str(signature_path)],
                       capture_output=True, check=True, timeout=10)
        return json.dumps(dict(schema_version=1, kind=kind, key_id=key_id, signed_at=at,
                               payload_sha256=payload_sha, payload=payload,
                               signature=base64.b64encode(signature_path.read_bytes()).decode()),
                          separators=(",", ":")).encode()

    checkpoint_directory = root / "checkpoints"
    checkpoint_directory.mkdir(mode=0o700)
    current_workspaces = []
    original_workspaces = []
    for n in (1, 2):
        workspace = dict(id=ident(n), name=f"Fixture domain {n}", state="active", version=1,
                         archived_at="", retention_until="")
        payload = dict(schema_version=1, database_schema=CURRENT_SCHEMA, installation_id=ident(10), capture_id=ident(20+n),
                       captured_at=earlier, captured_by=ident(30+n), reason="Synthetic current checkpoint",
                       source_cursor=5, workspace=workspace, members=[dict(user_id=ident(30+n),
                       identity_hash=sha(f"identity-{n}".encode()), active=True, role="admin", sites=[])],
                       credentials=[], policies=[], holds=[], runs=[], history=[], ledger=[])
        raw = sign("noc.retention-checkpoint", payload, "checkpoint")
        (checkpoint_directory / f"{ident(n)}.json").write_bytes(raw)
        current_workspaces.append(dict(**workspace, checkpoint_sha256=sha(raw), payload_sha256=sha(canonical(payload)),
                                      capture_id=payload["capture_id"], captured_at=earlier,
                                      checkpoint_key_id=keys["checkpoint"][2], source_cursor=5))
        original_workspaces.append(workspace)
    data = dict(schema_sha256=sha(b"schema fixture"), tables=[dict(name="workspaces", rows=2, sha256=sha(b"original rows"))])
    backup = dict(schema_version=1, kind="noc.logical-backup-source", id=ident(40), installation_id=ident(10),
                  database_schema=CURRENT_SCHEMA, database="synthetic_original", cluster_id="1", postgresql_version=170000,
                  wal_at_snapshot="0/A", started_at=earlier, completed_at=earlier, captured_by="offline_fixture",
                  archive_sha256=sha(b"NOT A DATABASE BACKUP"), archive_size=100,
                  workspaces=original_workspaces, data=data)
    installation = dict(schema_version=1, kind="noc.installation-recovery-source", id=ident(41),
                        installation_id=ident(10), database_schema=CURRENT_SCHEMA, captured_at=earlier,
                        captured_by="offline_fixture", reason="Synthetic installation metadata",
                        workspaces=current_workspaces)
    backup_raw, installation_raw = sign("noc.logical-backup-manifest", backup, "backup"), sign("noc.installation-recovery-manifest", installation, "installation")
    backup_path, installation_path = root / "backup.json", root / "installation.json"
    backup_path.write_bytes(backup_raw)
    installation_path.write_bytes(installation_raw)
    bflags = ["--backup-manifest", backup_path, "--backup-key", keys["backup"][1], "--expected-backup-sha256", sha(backup_raw)]
    restore = dict(schema_version=1, kind="noc.logical-restore-check", id=ident(42), backup_id=ident(40),
                   backup_sha256=sha(backup_raw), installation_id=ident(10), database_schema=CURRENT_SCHEMA,
                   target_database="synthetic_target", target_cluster_id="1",
                   checked_at=(now-timedelta(minutes=30)).isoformat(), checked_by="offline_fixture",
                   tables=1, data_verified=True, restore_executed=False, release_supported=False)
    source_path, restore_path = root / "restore-source.json", root / "restore.json"
    source_path.write_bytes(canonical(restore))
    run("restore-check-seal", "--source", source_path, "--key", keys["restore"][0], "--output", restore_path, *bflags)
    assert restore_path.stat().st_mode & 0o777 == 0o600
    sealed_restore = restore_path.read_bytes()
    run("restore-check-verify", "--manifest", restore_path, "--key", keys["restore"][1],
        "--expected-sha256", sha(sealed_restore), *bflags, contains="backup binding")
    # Independent OpenSSL restore signature must interoperate with Go too.
    restore_path.write_bytes(sign("noc.logical-restore-manifest", restore, "restore"))
    run("restore-check-verify", "--manifest", restore_path, "--key", keys["restore"][1],
        "--expected-sha256", sha(restore_path.read_bytes()), *bflags)
    checks.append("original restore source sealing/verification, private output and independent OpenSSL interoperability")

    storage = dict(schema_version=1, kind="noc.encrypted-backup-source", id=ident(43), installation_id=ident(10),
                   database_schema=CURRENT_SCHEMA, backup_id=ident(40), backup_manifest_sha256=sha(backup_raw),
                   archive_sha256=backup["archive_sha256"], archive_size=100,
                   ciphertext_sha256=sha(b"NOT ENCRYPTION"), ciphertext_size=120,
                   encryption="openpgp-symmetric-aes256-mdc", storage_key_id=sha(b"synthetic key identity"),
                   protected_at=at, protected_by="offline_fixture", reason="Metadata fixture only")
    storage_path = root / "storage.json"
    storage_path.write_bytes(sign("noc.encrypted-backup-manifest", storage, "storage"))
    preservation = dict(schema_version=1, kind="noc.current-content-backup-source",
                        scope="complete_current_installation_snapshot_bound_to_workspace_checkpoints",
                        backup=backup, current=dict(installation_manifest_sha256=sha(installation_raw),
                        workspaces=current_workspaces, reason="Signed fixture only; no full content captured"),
                        release_supported=False, backup_manifest_sha256=sha(backup_raw))
    preservation_path = root / "preservation.json"
    preservation_path.write_bytes(sign("noc.current-content-backup-manifest", preservation, "preservation"))
    inspection = dict(schema_version=1, kind="noc.current-content-restore-check", scope=preservation["scope"],
                      preservation_sha256=sha(preservation_path.read_bytes()),
                      installation_manifest_sha256=sha(installation_raw), inspection=restore,
                      current_snapshot_verified=True, release_supported=False)
    inspection_path = root / "preservation-restore.json"
    inspection_path.write_bytes(sign("noc.current-content-restore-manifest", inspection, "preservation-restore"))
    content_origins = ["--preservation-manifest", preservation_path,
                      "--preservation-key", keys["preservation"][1],
                      "--expected-preservation-sha256", sha(preservation_path.read_bytes()),
                      "--preservation-restore-manifest", inspection_path,
                      "--preservation-restore-key", keys["preservation-restore"][1],
                      "--expected-preservation-restore-sha256", sha(inspection_path.read_bytes())]
    origins = bflags + content_origins + ["--installation-manifest", installation_path, "--installation-key", keys["installation"][1],
                       "--expected-installation-sha256", sha(installation_raw), "--restore-manifest", restore_path,
                       "--restore-key", keys["restore"][1], "--expected-restore-sha256", sha(restore_path.read_bytes()),
                       "--storage-manifest", storage_path, "--storage-key", keys["storage"][1],
                       "--expected-storage-sha256", sha(storage_path.read_bytes()), "--directory", checkpoint_directory,
                       "--checkpoint-key", keys["checkpoint"][1]]
    reviewed = [dict(**w, target_state="suspended", target_version=2, target_cursor=5,
                     access_receipt_id=ident(50+n), access_receipt_sha256=sha(f"access-{n}".encode()),
                     evidence_receipt_id=ident(60+n), evidence_receipt_sha256=sha(f"evidence-{n}".encode()))
                for n,w in enumerate(current_workspaces)]
    reference = dict(restore, id=ident(47), target_database="synthetic_original_reference")
    original_rows = dict(scope="complete_original_rows_after_exact_recovery_transformations", reference=reference, tables=1, original_rows=2, prefixes=[], content_verified=True, release_supported=False)
    review = dict(schema_version=3, kind="noc.recovery-review-source", id=ident(44),
                  scope="complete_workspace_reconciliation_with_verified_original_rows",
                  installation_id=ident(10), database_schema=CURRENT_SCHEMA, recovery_id=ident(45),
                  recovery_started_at=(now-timedelta(minutes=10)).isoformat(), gate_receipt_sha256=sha(b"gate fixture"),
                  backup_id=ident(40), backup_sha256=sha(backup_raw), installation_manifest_sha256=sha(installation_raw),
                  restore_id=ident(42), restore_manifest_sha256=sha(restore_path.read_bytes()),
                  preservation_manifest_sha256=sha(preservation_path.read_bytes()),
                  preservation_restore_manifest_sha256=sha(inspection_path.read_bytes()),
                  current_snapshot_verified=True, storage_id=ident(43),
                  storage_manifest_sha256=sha(storage_path.read_bytes()), storage_key_id=storage["storage_key_id"],
                  target_database="synthetic_target", target_cluster_id="1", captured_at=at, captured_by="offline_fixture",
                  reason="Synthetic metadata review; no database inspection", workspaces=reviewed, data=data, original_rows=original_rows,
                  fence=dict(sessions=0, oidc_states=0, active_credentials=0, active_workspaces=0,
                             unfenced_jobs=0, live_paging_intents=0), release_supported=False)
    source_path, review_path = root / "review-source.json", root / "review.json"
    source_path.write_bytes(canonical(review))
    run("recovery-review-seal", "--source", source_path, "--key", keys["review"][0], "--output", review_path, *origins)
    original_review = review_path.read_bytes()
    assert review_path.stat().st_mode & 0o777 == 0o600
    verify_args = ["--manifest", review_path, "--key", keys["review"][1], "--expected-sha256", sha(original_review)]
    run("recovery-review-verify", *verify_args, contains="2 workspaces")
    review_path.write_bytes(sign("noc.recovery-review-manifest", review, "review"))
    run("recovery-review-verify", "--manifest", review_path, "--key", keys["review"][1],
        "--expected-sha256", sha(review_path.read_bytes()), contains="release remains unsupported")
    checks.append("two-workspace format-3 review sealing with six independent origin keys plus checkpoint trust; OpenSSL/Go review interoperability")

    # Original-row reference assertions cannot be inferred from a signed
    # metadata review alone; offline sealing binds complete census to backup.
    original_source = source_path.read_bytes()
    denied_original = root / "denied-original-rows.json"
    for name in ("false_contents", "wrong_census", "reference_alias", "reference_backup"):
        changed = copy.deepcopy(review)
        if name == "false_contents": changed["original_rows"]["content_verified"] = False
        if name == "wrong_census": changed["original_rows"]["original_rows"] += 1
        if name == "reference_alias": changed["original_rows"]["reference"]["target_database"] = review["target_database"]
        if name == "reference_backup": changed["original_rows"]["reference"]["backup_sha256"] = sha(b"wrong reference origin")
        source_path.write_bytes(canonical(changed))
        run("recovery-review-seal", "--source", source_path, "--key", keys["review"][0],
            "--output", denied_original, *origins, succeeds=False)
        assert not denied_original.exists()
    source_path.write_bytes(original_source)
    env["NOC_RECOVERY_URL"] = "missing-reference-private-canary"
    result = run("recovery-review", "--output", denied_original, "--reason", "Missing reference", *origins,
                 succeeds=False, contains="NOC_REFERENCE_URL")
    assert "missing-reference-private-canary" not in result.stdout+result.stderr
    del env["NOC_RECOVERY_URL"]
    reference_secret = root / "reference-url"
    reference_secret.write_text("reference-private-canary")
    reference_secret.chmod(0o600)
    env["NOC_REFERENCE_URL_FILE"] = str(reference_secret)
    result = run("recovery-review", "-h")
    assert "reference-private-canary" not in result.stdout+result.stderr
    env["NOC_REFERENCE_URL"] = "conflicting-private-canary"
    result = run("recovery-review", "-h", succeeds=False, contains="set either NOC_REFERENCE_URL")
    assert "conflicting-private-canary" not in result.stdout+result.stderr
    del env["NOC_REFERENCE_URL"]
    del env["NOC_REFERENCE_URL_FILE"]
    checks.append("original-row/reference census, false claims and target/backup aliases denied; required separate reference and private credential-file loading/redaction")

    before = review_path.read_bytes()
    run("recovery-review-seal", "--source", source_path, "--key", keys["review"][0], "--output", review_path, *origins, succeeds=False)
    assert review_path.read_bytes() == before
    run("recovery-review-verify", "--manifest", review_path, "--key", keys["review"][1],
        "--expected-sha256", "0"*64, succeeds=False, contains="digest")
    run("recovery-review-verify", "--manifest", review_path, "--key", keys["backup"][1],
        "--expected-sha256", sha(before), succeeds=False)
    keys["review"][0].chmod(0o640)
    run("recovery-review-seal", "--source", source_path, "--key", keys["review"][0], "--output", root/"weak.json", *origins, succeeds=False, contains="private")
    keys["review"][0].chmod(0o600)
    checks.append("overwrite, untrusted signing key, stale digest and weak private-key permissions denied")

    denied_output = root / "denied.json"
    for mutation in ("backup_sha256", "storage_key_id"):
        changed = copy.deepcopy(review)
        changed[mutation] = sha(b"changed")
        source_path.write_bytes(canonical(changed))
        run("recovery-review-seal", "--source", source_path, "--key", keys["review"][0], "--output", denied_output, *origins, succeeds=False)
        assert not denied_output.exists()
    changed = copy.deepcopy(review)
    changed["workspaces"] = changed["workspaces"][:1]
    source_path.write_bytes(canonical(changed))
    run("recovery-review-seal", "--source", source_path, "--key", keys["review"][0], "--output", denied_output, *origins, succeeds=False)
    source_path.write_bytes(canonical(review))
    checkpoint_path = checkpoint_directory / f"{ident(2)}.json"
    checkpoint_bytes = checkpoint_path.read_bytes()
    checkpoint_path.unlink()
    run("recovery-review-seal", "--source", source_path, "--key", keys["review"][0], "--output", denied_output, *origins, succeeds=False)
    checkpoint_path.write_bytes(checkpoint_bytes+b" ")
    run("recovery-review-seal", "--source", source_path, "--key", keys["review"][0], "--output", denied_output, *origins, succeeds=False, contains="digest")
    checkpoint_path.write_bytes(checkpoint_bytes)
    checks.append("changed original/storage identity, missing workspace and missing/tampered independently indexed checkpoint denied before publication")

    denied_output = root / "content-denied.json"
    old_inspection = inspection_path.read_bytes()
    changed_inspection = copy.deepcopy(inspection)
    changed_inspection["inspection"]["id"] = ident(99)
    inspection_path.write_bytes(sign("noc.current-content-restore-manifest", changed_inspection, "preservation-restore"))
    changed_origins = origins.copy()
    changed_origins[changed_origins.index("--expected-preservation-restore-sha256")+1] = sha(inspection_path.read_bytes())
    run("recovery-review-seal", "--source", source_path, "--key", keys["review"][0],
        "--output", denied_output, *changed_origins, succeeds=False, contains="inspections differ")
    assert not denied_output.exists()
    inspection_path.write_bytes(old_inspection)
    # Missing independently trusted content artifacts cannot be replaced by a signed review assertion.
    no_content_origins = bflags + origins[len(bflags)+len(content_origins):]
    run("recovery-review-seal", "--source", source_path, "--key", keys["review"][0],
        "--output", denied_output, *no_content_origins, succeeds=False, contains="each origin")
    assert not denied_output.exists()
    for field, value in [("schema_version",1), ("schema_version",2), ("current_snapshot_verified",False),
                         *[("database_schema", schema) for schema in sorted({21, CURRENT_SCHEMA - 1, CURRENT_SCHEMA + 1} - {CURRENT_SCHEMA})],
                         ("preservation_manifest_sha256",sha(b"another capture")),
                         ("preservation_restore_manifest_sha256",sha(b"another inspection"))]:
        changed = copy.deepcopy(review)
        changed[field] = value
        source_path.write_bytes(canonical(changed))
        run("recovery-review-seal", "--source", source_path, "--key", keys["review"][0],
            "--output", denied_output, *origins, succeeds=False)
        assert not denied_output.exists()
        review_path.write_bytes(sign("noc.recovery-review-manifest", changed, "review"))
        # Offline signature verification enforces format/completeness; source trust is checked by sealing/check.
        run("recovery-review-verify", "--manifest", review_path, "--key", keys["review"][1],
            "--expected-sha256",sha(review_path.read_bytes()), succeeds=field.endswith("sha256"))
    source_path.write_bytes(canonical(review))
    checks.append("mandatory independently signed content capture/inspection, exact original inspection identity, legacy format, obsolete/future database schema and false content claims enforced before publication")

    changed = json.loads(before)
    changed["payload"]["data"]["tables"][0]["sha256"] = sha(b"changed target")
    review_path.write_bytes(canonical(changed))
    run("recovery-review-verify", "--manifest", review_path, "--key", keys["review"][1],
        "--expected-sha256", sha(review_path.read_bytes()), succeeds=False, contains="payload hash")
    changed = copy.deepcopy(review)
    changed["release_supported"] = True
    review_path.write_bytes(sign("noc.recovery-review-manifest", changed, "review"))
    run("recovery-review-verify", "--manifest", review_path, "--key", keys["review"][1],
        "--expected-sha256", sha(review_path.read_bytes()), succeeds=False)
    source_path.write_bytes(b'{"schema_version":1,'+canonical(review)[1:])
    run("recovery-review-seal", "--source", source_path, "--key", keys["review"][0], "--output", denied_output, *origins, succeeds=False, contains="duplicate")
    checks.append("tampered signed snapshot, correctly signed release claim and ambiguous duplicate-key source denied")
    for command in ("restore-check-seal", "restore-check-verify", "recovery-review", "recovery-review-seal", "recovery-review-verify", "recovery-review-check"):
        run(command, "-h", contains="Usage")
        run(command, succeeds=False, contains="required")
        run(command, "unexpected", succeeds=False, contains="positional")
    checks.append("six command help/required argument/positional denial paths")

print(json.dumps(dict(status="passed", checks=checks, fixture_signed_by="OpenSSL Ed25519 with separate origin keys",
                      database_schema=CURRENT_SCHEMA, cli_sha256=sha(CLI.read_bytes()),
                      database_inspection_executed=False, encryption_executed=False, restore_executed=False,
                      protected_custody_verified=False, release_supported=False), indent=2))
