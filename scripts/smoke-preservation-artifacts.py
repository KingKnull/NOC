"""Offline current-content CLI signature/publication checks.

OpenSSL signs metadata fixtures. Archive bytes are synthetic and the TOC tool
is an explicitly labeled descriptor stub. No pg_dump, database restore,
encryption, full content recovery or protected custody is qualified here.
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
env = {k: v for k,v in os.environ.items() if not k.startswith("NOC_")}
checks = []


def sha(raw): return hashlib.sha256(raw).hexdigest()
def canonical(value): return json.dumps(value,sort_keys=True,separators=(",", ":")).encode()


def run(*args,succeeds=True,contains=None):
    result = subprocess.run([str(CLI),*map(str,args)],env=env,capture_output=True,text=True,timeout=20)
    assert (result.returncode==0)==succeeds,result.stdout+result.stderr
    if contains: assert contains in result.stdout+result.stderr,result.stdout+result.stderr
    return result


with tempfile.TemporaryDirectory(prefix="noc-preservation-smoke-") as temporary:
    root = Path(temporary)
    keys = {}
    for name in ("backup","installation","checkpoint","preservation","inspection"):
        private,public = root/f"{name}-private.pem",root/f"{name}-public.pem"
        run("bundle-keygen","--private",private,"--public",public)
        der = subprocess.run(["openssl","pkey","-in",str(private),"-pubout","-outform","DER"],capture_output=True,check=True,timeout=10).stdout
        assert der[:12]==bytes.fromhex("302a300506032b6570032100") and len(der)==44
        keys[name]=(private,public,sha(der[12:]))
    now = datetime.now(timezone.utc)
    at,earlier,completed = now.isoformat(),(now-timedelta(hours=1)).isoformat(),(now-timedelta(minutes=5)).isoformat()
    def ident(number): return f"83000000-0000-4000-8000-{number:012d}"
    def sign(kind,payload,signer):
        private,_,key_id=keys[signer]
        payload_sha=sha(canonical(payload))
        domain="noc/evidence-checkpoint/v1" if kind=="noc.retention-checkpoint" else "noc/recovery-proof/v1"
        message=f"{domain}\n{kind}\n{key_id}\n{at}\n{payload_sha}".encode()
        message_path,signature_path=root/"message",root/"signature"
        message_path.write_bytes(message)
        subprocess.run(["openssl","pkeyutl","-sign","-rawin","-inkey",str(private),"-in",str(message_path),"-out",str(signature_path)],capture_output=True,check=True,timeout=10)
        return json.dumps(dict(schema_version=1,kind=kind,key_id=key_id,signed_at=at,payload_sha256=payload_sha,payload=payload,signature=base64.b64encode(signature_path.read_bytes()).decode()),separators=(",", ":")).encode()
    checkpoint_directory=root/"checkpoints";checkpoint_directory.mkdir(mode=0o700)
    originals,current=[],[]
    for n in (1,2):
        w=dict(id=ident(n),name=f"Fixture preserved domain {n}",state="active",version=1,archived_at="",retention_until="")
        payload=dict(schema_version=1,database_schema=CURRENT_SCHEMA,installation_id=ident(10),capture_id=ident(20+n),captured_at=earlier,captured_by=ident(30+n),reason="Synthetic metadata only",source_cursor=5,workspace=w,members=[dict(user_id=ident(30+n),identity_hash=sha(f"identity-{n}".encode()),active=True,role="admin",sites=[])],credentials=[],policies=[],holds=[],runs=[],history=[],ledger=[])
        raw=sign("noc.retention-checkpoint",payload,"checkpoint")
        (checkpoint_directory/f"{ident(n)}.json").write_bytes(raw)
        originals.append(w)
        current.append(dict(**w,checkpoint_sha256=sha(raw),payload_sha256=sha(canonical(payload)),capture_id=payload["capture_id"],captured_at=earlier,checkpoint_key_id=keys["checkpoint"][2],source_cursor=5))
    directory=root/"bundle";directory.mkdir(mode=0o700)
    archive=b"PGDMPSYNTHETIC_METADATA_FIXTURE_NOT_A_DATABASE_BACKUP\n"
    (directory/"database.dump").write_bytes(archive)
    tool_directory=root/"toc-stub";tool_directory.mkdir(mode=0o700)
    tool=tool_directory/"pg_restore"
    tool.write_text('#!/bin/sh\n[ "$1" = --list ] && [ "$2" = /proc/self/fd/3 ] || exit 2\nIFS= read -r data < /proc/self/fd/3\n[ "$data" = PGDMPSYNTHETIC_METADATA_FIXTURE_NOT_A_DATABASE_BACKUP ] || exit 3\n')
    tool.chmod(0o700)
    backup=dict(schema_version=1,kind="noc.logical-backup-source",id=ident(40),installation_id=ident(10),database_schema=CURRENT_SCHEMA,database="synthetic_original",cluster_id="1",postgresql_version=170000,wal_at_snapshot="0/A",started_at=earlier,completed_at=completed,captured_by="offline_fixture",archive_sha256=sha(archive),archive_size=len(archive),workspaces=originals,data=dict(schema_sha256=sha(b"schema fixture"),tables=[dict(name="workspaces",rows=2,sha256=sha(b"raw row fixture"))]))
    installation=dict(schema_version=1,kind="noc.installation-recovery-source",id=ident(41),installation_id=ident(10),database_schema=CURRENT_SCHEMA,captured_at=earlier,captured_by="offline_fixture",reason="Synthetic current metadata",workspaces=current)
    bRaw,iRaw=sign("noc.logical-backup-manifest",backup,"backup"),sign("noc.installation-recovery-manifest",installation,"installation")
    bPath,iPath=directory/"backup-manifest.json",root/"installation.json"
    bPath.write_bytes(bRaw);iPath.write_bytes(iRaw)
    origins=["--backup-manifest",bPath,"--backup-key",keys["backup"][1],"--expected-backup-sha256",sha(bRaw),"--installation-manifest",iPath,"--installation-key",keys["installation"][1],"--expected-installation-sha256",sha(iRaw),"--checkpoint-directory",checkpoint_directory,"--checkpoint-key",keys["checkpoint"][1]]
    capture=dict(schema_version=1,kind="noc.current-content-backup-source",scope="complete_current_installation_snapshot_bound_to_workspace_checkpoints",backup=backup,current=dict(installation_manifest_sha256=sha(iRaw),workspaces=current,reason="Synthetic current-content assertion, no database capture"),release_supported=False)
    capture_path=directory/"preservation-source.json";capture_path.write_bytes(canonical(capture))
    preservation_path=root/"preservation.json"
    seal_args=["--directory",directory,"--pg-bin",tool_directory,"--key",keys["preservation"][0],"--output",preservation_path,*origins]
    run("preservation-seal",*seal_args)
    assert preservation_path.stat().st_mode&0o777==0o600
    pRaw=preservation_path.read_bytes()
    verify_args=["--directory",directory,"--pg-bin",tool_directory,"--manifest",preservation_path,"--key",keys["preservation"][1],"--expected-sha256",sha(pRaw),*origins]
    run("preservation-verify",*verify_args,contains="2 checkpoint bindings")
    run("preservation-seal",*seal_args,succeeds=False)
    assert preservation_path.read_bytes()==pRaw
    checks.append("private no-overwrite current-content sealing and independent parent/checkpoint signatures; labeled descriptor TOC stub")
    pSource=dict(**capture,backup_manifest_sha256=sha(bRaw))
    pRaw=sign("noc.current-content-backup-manifest",pSource,"preservation")
    preservation_path.write_bytes(pRaw)
    verify_args[verify_args.index("--expected-sha256")+1]=sha(pRaw)
    run("preservation-verify",*verify_args)
    pOrigins=[*origins,"--preservation-manifest",preservation_path,"--preservation-key",keys["preservation"][1],"--expected-preservation-sha256",sha(pRaw)]
    inspection=dict(schema_version=1,kind="noc.current-content-restore-check",scope=capture["scope"],preservation_sha256=sha(pRaw),installation_manifest_sha256=sha(iRaw),inspection=dict(id=ident(42),schema_version=1,kind="noc.logical-restore-check",backup_id=ident(40),backup_sha256=sha(bRaw),installation_id=ident(10),database_schema=CURRENT_SCHEMA,target_database="synthetic_isolated",target_cluster_id="1",checked_at=at,checked_by="offline_fixture_no_restore",tables=1,data_verified=True,restore_executed=False,release_supported=False),current_snapshot_verified=True,release_supported=False)
    inspection_source,inspection_path=root/"inspection-source.json",root/"inspection.json"
    inspection_source.write_bytes(canonical(inspection))
    run("preservation-restore-seal","--source",inspection_source,"--key",keys["inspection"][0],"--output",inspection_path,*pOrigins)
    assert inspection_path.stat().st_mode&0o777==0o600
    run("preservation-restore-verify","--manifest",inspection_path,"--key",keys["inspection"][1],"--expected-sha256",sha(inspection_path.read_bytes()),*pOrigins)
    inspection_path.write_bytes(sign("noc.current-content-restore-manifest",inspection,"inspection"))
    run("preservation-restore-verify","--manifest",inspection_path,"--key",keys["inspection"][1],"--expected-sha256",sha(inspection_path.read_bytes()),*pOrigins)
    checks.append("separate preservation/inspection keys and independent OpenSSL/Go domain interoperability with full origin bindings")
    changed=copy.deepcopy(pSource);changed["release_supported"]=True
    preservation_path.write_bytes(sign("noc.current-content-backup-manifest",changed,"preservation"))
    bad_args=verify_args.copy();bad_args[bad_args.index("--expected-sha256")+1]=sha(preservation_path.read_bytes())
    run("preservation-verify",*bad_args,succeeds=False)
    preservation_path.write_bytes(pRaw)
    changed=copy.deepcopy(inspection);changed["inspection"]["backup_sha256"]=sha(b"wrong origin")
    inspection_source.write_bytes(canonical(changed))
    denied=root/"denied.json"
    run("preservation-restore-seal","--source",inspection_source,"--key",keys["inspection"][0],"--output",denied,*pOrigins,succeeds=False)
    assert not denied.exists()
    capture_path.write_bytes(b'{"schema_version":1,'+canonical(capture)[1:])
    new_seal=seal_args.copy();new_seal[new_seal.index("--output")+1]=denied
    run("preservation-seal",*new_seal,succeeds=False,contains="duplicate")
    capture_path.write_bytes(canonical(capture))
    (directory/"database.dump").write_bytes(archive+b"altered")
    run("preservation-verify",*verify_args,succeeds=False,contains="archive bytes")
    (directory/"database.dump").write_bytes(archive)
    missing_checkpoint=checkpoint_directory/f"{ident(2)}.json"
    checkpoint=missing_checkpoint.read_bytes();missing_checkpoint.unlink()
    run("preservation-verify",*verify_args,succeeds=False)
    missing_checkpoint.write_bytes(checkpoint)
    checks.append("correctly signed release, changed original binding, duplicate JSON, altered archive and missing current workspace denied")
    for command in ("preservation-capture","preservation-seal","preservation-verify","preservation-restore-check","preservation-restore-seal","preservation-restore-verify"):
        run(command,"-h",contains="Usage")
        run(command,succeeds=False,contains="required")
        run(command,"unexpected",succeeds=False,contains="positional")
    checks.append("six command help/required argument/positional denial paths")
    for schema in sorted({21, CURRENT_SCHEMA - 1, CURRENT_SCHEMA + 1} - {CURRENT_SCHEMA}):
        changed = copy.deepcopy(capture)
        changed["backup"]["database_schema"] = schema
        capture_path.write_bytes(canonical(changed))
        denied = root / f"schema-{schema}-denied.json"
        bad_seal = seal_args.copy()
        bad_seal[bad_seal.index("--output") + 1] = denied
        run("preservation-seal", *bad_seal, succeeds=False)
        assert not denied.exists()
    checks.append("obsolete/future complete backup schema denied without preservation publication")

print(json.dumps(dict(status="passed",checks=checks,database_schema=CURRENT_SCHEMA,cli_sha256=sha(CLI.read_bytes()),fixture_signed_by="OpenSSL Ed25519 with separate trust keys",archive_toc_stub_used=True,pg_dump_executed=False,database_restore_executed=False,encryption_executed=False,full_held_content_recovery_verified=False,protected_custody_verified=False,release_supported=False),indent=2))
