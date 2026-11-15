#!/usr/bin/env python3
"""Observe/reap private bootstrap syscall deaths on frozen disposable sources."""
import argparse
import base64
import hashlib
import json
import os
from pathlib import Path
import re
import select
import shutil
import signal
import stat
import subprocess
import tarfile
import time

ROOT = Path(__file__).resolve().parents[1]
PENDING = "bootstrap-pending-v1.json"
COMPLETE = "bootstrap-complete-v1.json"
PHASES = ["before_create", "created", "partial_written", "written", "file_synced", "linked", "directory_synced", "file_closed"]
CLEANUP = ["before_remove", "removed", "removal_synced"]
FILES = {"metric": ["state.json"], "software": ["state.json", "initialized.json"], "log": ["buffer.key", "state.json"]}

def expected_cases():
    return {(family, mode, target, phase) for family, files in FILES.items()
            for mode in ["initial", "recovery"]
            for target in ([PENDING] if mode == "initial" else []) + files + [COMPLETE, "cleanup"]
            for phase in (CLEANUP if target == "cleanup" else PHASES)}

def qualify(cases):
    required = expected_cases()
    if len(cases) != len(required):
        return False
    seen = set()
    for case in cases:
        identity = tuple(case.get(k) for k in ["family", "mode", "target", "phase"])
        if identity not in required or identity in seen:
            return False
        seen.add(identity)
        if any(case.get(k) is not True for k in ["writer_reaped", "stopped_state_confirmed", "stopped_files_unchanged", "initial_bytes_preserved", "identity_preserved", "restart_stable", "never_used_state_verified", "completion_marker_validated", "opened"]):
            return False
        if case.get("failure_exit") != -signal.SIGKILL or case.get("events") != 0 or case.get("inspection_exit") != 0:
            return False
        if case["family"] != "log" and case.get("next_sequence") != 1:
            return False
    return seen == required

def digest(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()

def snapshot(directory):
    result = {}
    for path in directory.iterdir():
        meta = path.lstat()
        if not stat.S_ISREG(meta.st_mode) or meta.st_nlink != 1 or meta.st_mode & 0o077:
            raise ValueError("unsafe spool file")
        result[path.name] = {"sha256": digest(path), "bytes": meta.st_size, "links": meta.st_nlink}
    return result

def replace_once(body, before, after):
    if body.count(before) != 1:
        raise ValueError("source boundary changed; inspect before instrumenting")
    return body.replace(before, after, 1)

def instrument(text):
    start = text.index("func publishBootstrapFile(")
    end = text.index("\n// BeginBootstrap", start)
    body = text[start:end]
    body = replace_once(body, "\tf, err := OpenAnonymous(directory)", '\tobserveBootstrap(name,"before_create")\n\tf, err := OpenAnonymous(directory)')
    body = replace_once(body, "\tn, err := f.Write(raw)", '\tobserveBootstrap(name,"created")\n\thalf:=len(raw)/2\n\tfirst,err:=f.Write(raw[:half]);if err!=nil||first!=half{return errors.Join(err,io.ErrShortWrite)}\n\tobserveBootstrap(name,"partial_written")\n\tn, err := f.Write(raw[half:]);n+=first')
    body = replace_once(body, "\tif err = f.Sync();", '\tobserveBootstrap(name,"written")\n\tif err = f.Sync();')
    body = replace_once(body, "\tif err = LinkAnonymous(", '\tobserveBootstrap(name,"file_synced")\n\tif err = LinkAnonymous(')
    body = replace_once(body, "\tif err = directory.Sync();", '\tobserveBootstrap(name,"linked")\n\tif err = directory.Sync();')
    body = replace_once(body, "\treturn f.Close()", '\tobserveBootstrap(name,"directory_synced")\n\terr=f.Close();if err==nil{observeBootstrap(name,"file_closed")};return err')
    text = text[:start] + body + text[end:]
    text = replace_once(text, "\tif err = syscall.Unlinkat(int(directory.Fd()), BootstrapIntent);", '\tobserveBootstrap("cleanup","before_remove")\n\tif err = syscall.Unlinkat(int(directory.Fd()), BootstrapIntent);')
    text = replace_once(text, "\tif err = directory.Sync(); err != nil {\n\t\treturn false, err\n\t}\n\treturn true, nil", '\tobserveBootstrap("cleanup","removed")\n\tif err = directory.Sync(); err != nil {\n\t\treturn false, err\n\t}\n\tobserveBootstrap("cleanup","removal_synced")\n\treturn true, nil')
    return text

def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--name", required=True)
    parser.add_argument("--go", required=True)
    parser.add_argument("--disposable-lab", action="store_true")
    args = parser.parse_args()
    if not args.disposable_lab or os.geteuid() == 0 or not re.fullmatch(r"[a-z0-9][a-z0-9-]{0,64}", args.name):
        parser.error("explicit non-root disposable lab and safe name required")
    evidence = ROOT / "artifacts/verification"
    lab = ROOT / ".local/atlas-build" / args.name
    record = evidence / (args.name + ".json")
    if lab.exists() or record.exists():
        parser.error("existing evidence preserved; choose another name")
    lab.mkdir(mode=0o700)
    source = lab / "source"
    shutil.copytree(ROOT / "backend", source / "backend", ignore=shutil.ignore_patterns(".local", "__pycache__"))
    for relative in ["scripts/run-sentinel-bootstrap-crashes.py", "tests/integration/fixtures/bootstrap_publication_probe.go.txt", "tests/integration/test_sentinel_bootstrap_evidence.py", "docs/plans/SENTINEL-INTERRUPTED-PUBLICATION.md"]:
        path = source / relative
        path.parent.mkdir(parents=True, exist_ok=True)
        shutil.copy2(ROOT / relative, path)
    baseline = {str(p.relative_to(source)): digest(p) for p in sorted(source.rglob("*")) if p.is_file()}
    original_archive = evidence / (args.name + "-original-source.tar.gz")
    with tarfile.open(original_archive, "w:gz") as archive:
        for name in baseline:
            archive.add(source / name, arcname=name)
    path = source / "backend/internal/spoolpublish/bootstrap.go"
    path.write_text(instrument(path.read_text()))
    (source / "backend/internal/spoolpublish/bootstrap_observer.go").write_text('''package spoolpublish
import("fmt";"os";"syscall")
func observeBootstrap(name,phase string){
 if os.Getenv("ATLAS_BOOTSTRAP_PROBE")!="isolated-lab-v1"||name!=os.Getenv("ATLAS_BOOTSTRAP_TARGET")||phase!=os.Getenv("ATLAS_BOOTSTRAP_PHASE"){return}
 fmt.Println("BOOTSTRAP_PAUSED "+name+" "+phase)
 if err:=syscall.Kill(os.Getpid(),syscall.SIGSTOP);err!=nil{panic(err)}
 select{}
}
''')
    shutil.copy2(source / "tests/integration/fixtures/bootstrap_publication_probe.go.txt", source / "backend/internal/sentinel/bootstrap_probe_test.go")
    observed = {str(p.relative_to(source)): digest(p) for p in sorted(source.rglob("*")) if p.is_file()}
    manifest = evidence / (args.name + "-source.json")
    manifest.write_text(json.dumps({"baseline": baseline, "observed_overlay": observed}, indent=2) + "\n")
    archive_path = evidence / (args.name + "-source.tar.gz")
    with tarfile.open(archive_path, "w:gz") as archive:
        for name in observed:
            archive.add(source / name, arcname=name)
    report = {"format": "aether/sentinel-bootstrap-observation/v1", "status": "running", "source_manifest": str(manifest.relative_to(ROOT)), "source_manifest_sha256": digest(manifest), "source_archive": str(archive_path.relative_to(ROOT)), "source_archive_sha256": digest(archive_path), "original_source_archive": str(original_archive.relative_to(ROOT)), "original_source_archive_sha256": digest(original_archive), "cases": [], "commands": [], "errors": [], "scope": "Frozen test-only syscall overlays; no installed/native/store, accounting-inode interruption, power-loss or production qualification."}
    save = lambda: record.write_text(json.dumps(report, indent=2) + "\n")
    save()
    scratch = lab / "scratch"
    scratch.mkdir(mode=0o700)
    env = {k: v for k, v in os.environ.items() if not k.startswith(("ATLAS_BOOTSTRAP_", "NOC_TEST_"))}
    env.update(TMPDIR=str(scratch), GOTMPDIR=str(scratch), GOTOOLCHAIN="local", GOCACHE=str(ROOT / ".local/atlas-build/go-cache"), GORACE="atexit_sleep_ms=0")
    binary = lab / "bootstrap.test"
    def run(command, label, child_env=env):
        log = evidence / (args.name + "-" + label + ".log")
        timed_out = False
        with log.open("x") as output:
            child = subprocess.Popen(command, cwd=source / "backend", env=child_env, stdout=output, stderr=subprocess.STDOUT, start_new_session=True)
            try:
                code = child.wait(timeout=120)
            except subprocess.TimeoutExpired:
                timed_out = True
                os.killpg(child.pid, signal.SIGKILL)
                code = child.wait()
        report["commands"].append({"command":command,"exit_code":code,"timed_out":timed_out,"child_reaped":True,"log":str(log.relative_to(ROOT)),"log_sha256":digest(log)})
        save()
        if code:
            raise RuntimeError("command failed: " + label)
        return log
    def kill_at(queue, family, target, phase, label):
        child_env = dict(env, ATLAS_BOOTSTRAP_PROBE="isolated-lab-v1", ATLAS_BOOTSTRAP_FAMILY=family, ATLAS_BOOTSTRAP_DIRECTORY=str(queue), ATLAS_BOOTSTRAP_TARGET=target, ATLAS_BOOTSTRAP_PHASE=phase)
        child = subprocess.Popen([str(binary), "-test.run=^TestBootstrapPublicationProbe$", "-test.timeout=20s"], cwd=source / "backend", env=child_env, stdout=subprocess.PIPE, stderr=subprocess.STDOUT, start_new_session=True)
        raw = b""
        try:
            deadline = time.monotonic() + 15
            paused = False
            while time.monotonic() < deadline and not paused:
                if not select.select([child.stdout], [], [], .1)[0]:
                    continue
                chunk = os.read(child.stdout.fileno(), 8192)
                if not chunk:
                    raise RuntimeError("probe ended before selected boundary")
                raw += chunk
                paused = ("BOOTSTRAP_PAUSED " + target + " " + phase).encode() in raw.splitlines()
            if not paused:
                raise RuntimeError("selected boundary missing")
            while time.monotonic() < deadline:
                if re.search(r"^State:\s+T", (Path("/proc") / str(child.pid) / "status").read_text(), re.M):
                    break
                time.sleep(.01)
            else:
                raise RuntimeError("stopped state not confirmed")
            before = snapshot(queue)
            os.killpg(child.pid, signal.SIGKILL)
            code = child.wait(timeout=5)
            raw += child.stdout.read()
            if code != -signal.SIGKILL or snapshot(queue) != before:
                raise RuntimeError("death/reaping modified stopped files")
            return before
        finally:
            if child.poll() is None:
                os.killpg(child.pid, signal.SIGKILL)
                child.wait(timeout=5)
            child.stdout.close()
            (evidence / (args.name + "-" + label + "-writer.log")).write_bytes(raw)
    try:
        run([args.go, "test", "-c", "-race", "-o", str(binary), "./internal/sentinel"], "build")
        for family, mode, target, phase in sorted(expected_cases()):
            label = "-".join([family, mode, target.replace(".json", ""), phase])
            case_dir = lab / label
            case_dir.mkdir(mode=0o700)
            queue = case_dir / "queue"
            if mode == "recovery":
                kill_at(queue, family, PENDING, "directory_synced", label + "-seed")
            before = kill_at(queue, family, target, phase, label)
            expected_files = {}
            if (queue / PENDING).exists():
                bundle = json.loads((queue / PENDING).read_bytes())
                expected_files = {f["name"]: hashlib.sha256(base64.b64decode(f["data"], validate=True)).hexdigest() for f in bundle["files"]}
            for name in FILES[family]:
                if name in before:
                    expected_files[name] = before[name]["sha256"]
            inspection = case_dir / "inspection"
            shutil.copytree(queue, inspection)
            inspect_env = dict(env, ATLAS_BOOTSTRAP_PROBE="isolated-lab-v1", ATLAS_BOOTSTRAP_FAMILY=family, ATLAS_BOOTSTRAP_DIRECTORY=str(inspection))
            command = [str(binary), "-test.run=^TestBootstrapPublicationProbe$", "-test.timeout=20s"]
            log = run(command, label + "-inspection", inspect_env)
            rows = [json.loads(line[len("BOOTSTRAP_INSPECT "):]) for line in log.read_text().splitlines() if line.startswith("BOOTSTRAP_INSPECT ")]
            if len(rows) != 1:
                raise RuntimeError("inspection missing or duplicated")
            result = rows[0]
            final = snapshot(inspection)
            again = run(command, label + "-restart", inspect_env)
            other = [json.loads(line[len("BOOTSTRAP_INSPECT "):]) for line in again.read_text().splitlines() if line.startswith("BOOTSTRAP_INSPECT ")]
            state_path = queue / "state.json"
            state_raw = state_path.read_bytes() if state_path.exists() else None
            if state_raw is None and (queue / PENDING).exists():
                state_raw = next(base64.b64decode(f["data"]) for f in bundle["files"] if f["name"] == "state.json")
            identity_ok = True
            if state_raw is not None:
                state = json.loads(state_raw)
                identity_ok = result["producer_id"] == state["namespace" if family == "log" else "producer_id"]
                key = (queue / "buffer.key").read_bytes() if family == "log" and (queue / "buffer.key").exists() else next(base64.b64decode(f["data"]) for f in bundle["files"] if f["name"] == "buffer.key") if family == "log" else base64.b64decode(state["key"])
                identity_ok &= result["key_sha256"] == hashlib.sha256(key).hexdigest()
            case = dict(family=family, mode=mode, target=target, phase=phase, writer_reaped=True, stopped_state_confirmed=True, failure_exit=-signal.SIGKILL, stopped_files=before, stopped_files_unchanged=snapshot(queue)==before, initial_bytes_preserved=all(final.get(n,{}).get("sha256")==h for n,h in expected_files.items()), identity_preserved=bool(identity_ok), restart_stable=other==[result] and {n:v for n,v in snapshot(inspection).items() if n not in ["instance.lock", ".collector.lock"]}=={n:v for n,v in final.items() if n not in ["instance.lock", ".collector.lock"]}, opened=True, events=result["events"], next_sequence=result.get("next_sequence"), inspection_exit=0, result=result)
            case["never_used_state_verified"] = result["events"] == 0 and (result["positions"] == {} and result["active"] == {} if family == "log" else result["next_sequence"] == 1 and result.get("last_acknowledged", 0) == 0)
            case["completion_marker_validated"] = COMPLETE in result["file_sha256"]
            report["cases"].append(case)
            save()
        report["scope_passed"] = qualify(report["cases"])
        if not report["scope_passed"]:
            raise RuntimeError("full expected matrix did not qualify")
    except Exception as exc:
        report["errors"].append(str(exc))
    report["source_unchanged"] = observed == {str(p.relative_to(source)):digest(p) for p in source.rglob("*") if p.is_file()}
    report["status"] = "finished"
    report["exit_code"] = int(bool(report["errors"]) or not report.get("scope_passed") or not report["source_unchanged"])
    save()
    print(json.dumps({"evidence":str(record.relative_to(ROOT)),"exit_code":report["exit_code"],"cases":len(report["cases"])}))
    return report["exit_code"]

if __name__ == "__main__":
    raise SystemExit(main())
