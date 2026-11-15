#!/usr/bin/env python3
"""Freeze and verify owned configuration publication/recovery SIGKILL boundaries."""
import argparse
import hashlib
import json
import os
from pathlib import Path
import re
import shutil
import signal
import subprocess
import tarfile
import time

ROOT = Path(__file__).resolve().parents[1]
PHASES = {"initial": ["before_write", "partial", "written", "synced", "linked", "directory_synced"]}
for stage in ["replace", "legacy"]:
    PHASES[stage] = ["before_write", "partial", "written", "synced", "linked", "prepared_directory_synced", "before_commit", "committed", "commit_directory_synced"]
    PHASES["recovery_" + stage] = ["before_commit", "committed", "commit_directory_synced"]
    PHASES["duplicate_" + stage] = PHASES["recovery_" + stage]

def qualify(cases):
    expected = {(target, phase) for target, phases in PHASES.items() for phase in phases}
    seen = set()
    for case in cases:
        identity = (case.get("target"), case.get("phase"))
        if identity not in expected or identity in seen or case.get("signal") != "SIGKILL": return False
        seen.add(identity)
        if any(case.get(key) is not True for key in ["writer_reaped", "stopped_state_confirmed", "stopped_files_unchanged", "durable_prior_preserved", "identity_preserved", "approval_preserved", "restart_stable"]): return False
        for key in ["stopped_sha256", "final_sha256"]:
            if not isinstance(case.get(key), dict) or not case[key] or any(not isinstance(value, str) or not re.fullmatch(r"[a-f0-9]{64}", value) for value in case[key].values()): return False
        if set(case["final_sha256"]) != {"instance.lock", "identity.json", "applied.yaml"} or case.get("receipt_scope") != "component_fixture": return False
    return seen == expected

def digest(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()

def once(body, before, after):
    if body.count(before) != 1: raise ValueError("source boundary changed; inspect before instrumenting")
    return body.replace(before, after, 1)

def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--name", required=True)
    parser.add_argument("--go", required=True)
    parser.add_argument("--disposable-lab", action="store_true")
    args = parser.parse_args()
    if not args.disposable_lab or os.geteuid() == 0 or not re.fullmatch(r"[a-z0-9][a-z0-9-]{0,64}", args.name): parser.error("explicit non-root disposable lab and safe name required")
    lab = ROOT / ".local/atlas-build" / args.name
    evidence = ROOT / "artifacts/verification"
    record = evidence / (args.name + ".json")
    if lab.exists() or record.exists(): parser.error("existing evidence preserved; choose a new name")
    lab.mkdir(mode=0o700); source = lab / "source"
    shutil.copytree(ROOT / "backend", source / "backend", ignore=shutil.ignore_patterns(".local", "__pycache__"))
    for relative in ["scripts/run-sentinel-configuration-crashes.py", "tests/integration/fixtures/configuration_publication_probe.go.txt", "tests/integration/test_sentinel_configuration_evidence.py", "docs/plans/SENTINEL-APPROVED-CONFIGURATION.md"]:
        target = source / relative; target.parent.mkdir(parents=True, exist_ok=True); shutil.copy2(ROOT / relative, target)
    baseline = {str(p.relative_to(source)): digest(p) for p in sorted(source.rglob("*")) if p.is_file()}
    original = evidence / (args.name + "-original-source.tar.gz")
    with tarfile.open(original, "w:gz") as archive:
        for name in baseline: archive.add(source / name, arcname=name)
    path = source / "backend/internal/sentinel/anonymous_publication.go"
    body = path.read_text()
    body = once(body, "\tn, err := f.Write(raw)", '\tobserveConfiguration(name, "before_write")\n\tn, err := configurationObservedWrite(f, name, raw)')
    body = once(body, "\tif err = linkAnonymousAt(f, directory, name); err != nil {", '\tobserveConfiguration(name, "synced")\n\tif err = linkAnonymousAt(f, directory, name); err != nil {')
    body = once(body, "\tif err = directory.Sync(); err != nil {", '\tobserveConfiguration(name, "linked")\n\tif err = directory.Sync(); err != nil {')
    body = once(body, "\treturn f.Close()", '\tobserveConfiguration(name, "directory_synced")\n\treturn f.Close()')
    path.write_text(body)
    path = source / "backend/internal/spoolpublish/publication.go"
    body = path.read_text()
    body = once(body, "\tn, err := f.Write(raw)", '\tobserveConfiguration(target,"before_write")\n\tn, err := configurationObservedWrite(f,target,raw)')
    body = once(body, "\tif err = LinkAnonymous(f, directory, name); err != nil {", '\tobserveConfiguration(target,"synced")\n\tif err = LinkAnonymous(f, directory, name); err != nil {')
    body = once(body, "\tif err = directory.Sync(); err != nil {", '\tobserveConfiguration(target,"linked")\n\tif err = directory.Sync(); err != nil {')
    body = once(body, "\tif err = f.Close(); err != nil {", '\tobserveConfiguration(target,"prepared_directory_synced")\n\tif err = f.Close(); err != nil {')
    body = once(body, "\tif verified.duplicate {", '\tobserveConfiguration(c.target,"before_commit")\n\tif verified.duplicate {')
    body = once(body, "\treturn c.directory.Sync()", '\tobserveConfiguration(c.target,"committed")\n\terr=c.directory.Sync();if err==nil{observeConfiguration(c.target,"commit_directory_synced")};return err')
    path.write_text(body)
    observer = r'''package PACKAGE
import("fmt";"os";"syscall")
func observeConfiguration(target,phase string){
 stage:=os.Getenv("ATLAS_CONFIGURATION_TARGET")
 expected:="applied.yaml"
 if os.Getenv("ATLAS_CONFIGURATION_CHILD")!="isolated-lab-v1"||target!=expected||phase!=os.Getenv("ATLAS_CONFIGURATION_PHASE"){return}
 fmt.Println("CONFIGURATION_PAUSED "+stage+" "+phase)
 if err:=syscall.Kill(os.Getpid(),syscall.SIGSTOP);err!=nil{panic(err)};select{}
}
type configurationWriter interface{Write([]byte)(int,error)}
func configurationObservedWrite(file configurationWriter,target string,raw []byte)(int,error){
 half:=len(raw)/2;n,err:=file.Write(raw[:half]);if err!=nil||n!=half{return n,err};observeConfiguration(target,"partial")
 m,err:=file.Write(raw[half:]);n+=m;if err==nil&&n==len(raw){observeConfiguration(target,"written")};return n,err
}
'''
    for package in ["sentinel", "spoolpublish"]:
        (source / ("backend/internal/" + package + "/configuration_observer.go")).write_text(observer.replace("PACKAGE",package))
    shutil.copy2(source / "tests/integration/fixtures/configuration_publication_probe.go.txt", source / "backend/internal/sentinel/configuration_probe_test.go")
    observed = {str(p.relative_to(source)): digest(p) for p in sorted(source.rglob("*")) if p.is_file()}
    manifest = evidence / (args.name + "-source.json")
    manifest.write_text(json.dumps({"baseline": baseline, "observed_overlay": observed}, indent=2) + "\n")
    archive_path = evidence / (args.name + "-source.tar.gz")
    with tarfile.open(archive_path, "w:gz") as archive:
        for name in observed: archive.add(source / name, arcname=name)
    report = {"format":"aether/sentinel-configuration-observation/v1", "status":"running", "source_manifest":str(manifest.relative_to(ROOT)),"source_manifest_sha256":digest(manifest),"source_archive":str(archive_path.relative_to(ROOT)),"source_archive_sha256":digest(archive_path),"original_source_archive":str(original.relative_to(ROOT)),"original_source_archive_sha256":digest(original),"cases":[],"commands":[],"errors":[],"scope":"Frozen test-only signed configuration/private publication and recovery SIGKILL overlays with component certificate/approval fixtures; actual backend authority is verified separately; no installed database/store, media-loss or production qualification."}
    save = lambda: record.write_text(json.dumps(report, indent=2) + "\n")
    save()
    states = lab / "states"; states.mkdir(mode=0o700)
    scratch = lab / "scratch"; scratch.mkdir(mode=0o700)
    env = {key: value for key,value in os.environ.items() if not key.startswith(("ATLAS_CONFIGURATION_", "NOC_TEST_"))}
    env.update(TMPDIR=str(scratch),GOTMPDIR=str(scratch),GOTOOLCHAIN="local",GOCACHE=os.environ.get("GOCACHE", str(ROOT / ".local/atlas-build/go-cache")),GORACE="atexit_sleep_ms=0",ATLAS_CONFIGURATION_STATES=str(states),ATLAS_CONFIGURATION_LAB="isolated-lab-v1")
    binary = scratch / "configuration.test"
    def run(command,label,timeout=120):
        log = evidence / (args.name + "-" + label + ".log")
        with log.open("x") as output:
            child = subprocess.Popen(command,cwd=source/"backend",env=env,stdout=output,stderr=subprocess.STDOUT,start_new_session=True)
            timed_out = False
            try: code = child.wait(timeout=timeout)
            except subprocess.TimeoutExpired:
                timed_out = True; os.killpg(child.pid,signal.SIGKILL); code = child.wait()
            # A failing Go alarm must not leave stopped descendants behind.
            try: os.killpg(child.pid,signal.SIGKILL)
            except ProcessLookupError: pass
        report["commands"].append({"command":command,"exit_code":code,"timeout":timed_out,"log":str(log.relative_to(ROOT)),"log_sha256":digest(log)})
        save()
        return code,log
    code = 1
    try:
        code,_ = run([args.go,"test","-race","-c","-o",str(binary),"./internal/sentinel"],"build")
        if code == 0:
            report["binary_sha256"] = digest(binary)
            code,log = run([str(binary),"-test.run=^TestConfigurationPublicationBoundaries$","-test.v","-test.timeout=90s"],"crashes")
            for line in log.read_text().splitlines():
                if line.startswith("CONFIGURATION_CASE "): report["cases"].append(json.loads(line[len("CONFIGURATION_CASE "):]))
            report["skips"] = [line for line in log.read_text().splitlines() if "--- SKIP:" in line]
            report["qualified"] = code == 0 and not report["skips"] and qualify(report["cases"])
            if not report["qualified"]: code = 1
    except Exception as error: report["errors"].append(str(error)); code = 1
    finally:
        current = {str(p.relative_to(source)):digest(p) for p in sorted(source.rglob("*")) if p.is_file()}
        report["source_unchanged"] = current == observed
        report["working_tree_changed_since_snapshot"] = [name for name,value in baseline.items() if not (ROOT/name).is_file() or digest(ROOT/name)!=value]
        if not report["source_unchanged"] or report["working_tree_changed_since_snapshot"]: code = 1
        report["exit_code"] = code; report["status"] = "passed" if code == 0 else "failed"; report["finished_at_epoch"] = time.time(); save()
    print(json.dumps({"exit_code":code,"qualified":report.get("qualified",False),"cases":len(report["cases"]),"artifact":str(record.relative_to(ROOT))}))
    return code

if __name__ == "__main__": raise SystemExit(main())
