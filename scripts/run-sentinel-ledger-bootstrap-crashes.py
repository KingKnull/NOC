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
PHASES = ["before_write", "partial_header", "first_slot", "partial_second_header", "written", "synced"]
FILES = {"metric": ["state.json"], "software": ["state.json", "initialized.json"], "log": ["buffer.key", "state.json"]}

def expected_cases(mode="fixed"):
    return {(family, stage, "ledger", phase) for family in FILES
            for stage in (["initial"] if mode == "baseline" else ["initial", "recovery"])
            for phase in PHASES}

def qualify(cases, mode="fixed"):
    required = expected_cases(mode)
    if len(cases) != len(required): return False
    seen = set()
    for case in cases:
        identity = tuple(case.get(k) for k in ["family", "mode", "target", "phase"])
        if identity not in required or identity in seen: return False
        seen.add(identity)
        if any(case.get(k) is not True for k in ["writer_reaped", "stopped_state_confirmed", "stopped_files_unchanged", "initial_bytes_preserved", "identity_preserved"]): return False
        if case.get("failure_exit") != -signal.SIGKILL or case.get("inspection_exit") != 0: return False
        expected_open = mode != "baseline" or case["phase"] in ["before_write", "written", "synced"]
        if case.get("opened") is not expected_open: return False
        if expected_open:
            if mode=="fixed" and case.get("accounting_initial_preserved") is not True:return False
            if case.get("events") != 0 or case.get("restart_stable") is not True or case.get("completion_marker_validated") is not True or case.get("never_used_state_verified") is not True: return False
        elif case.get("failed_inspection_preserved") is not True or not case.get("error"): return False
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

def instrument_legacy(text, package):
    if package == "sentinel":
        start=text.index("func openScopedCapacityLedger(");end=text.index("\nfunc (l *capacityLedger) reject",start)
        body=text[start:end]
        body=replace_once(body,"\t\tn, err := f.WriteAt(raw, 0)","\t\tn, err := ledgerObservedWrite(f, raw)")
        body=replace_once(body,"\t\tl.revision = 2",'\t\tobserveLedger("synced")\n\t\tl.revision = 2')
    else:
        start=text.index("func Write(");end=len(text)
        body=text[start:end]
        body=replace_once(body,"\tn, err := file.WriteAt(raw, offset)","\tn, err := file.WriteAt(raw, offset)\n\tif len(raw)==FileBytes && offset==0 { n,err=ledgerObservedWrite(file,raw) }")
        # Remove the first whole write only for the initial observed path.
        body=replace_once(body,"\tn, err := file.WriteAt(raw, offset)\n\tif len(raw)==FileBytes && offset==0 { n,err=ledgerObservedWrite(file,raw) }","\tvar n int;var err error\n\tif len(raw)==FileBytes && offset==0 { n,err=ledgerObservedWrite(file,raw) } else { n,err=file.WriteAt(raw,offset) }")
        body=replace_once(body,"\treturn file.Sync()",'\terr=file.Sync();if err==nil && len(raw)==FileBytes && offset==0 {observeLedger("synced")};return err')
    return text[:start]+body+text[end:]

def instrument_locked(text):
    start=text.index("func appendBootstrapLocked(");end=text.index("\n}",start)+2
    body=text[start:end]
    body=replace_once(body,"\tn, err := lock.WriteAt(raw[len(prior):], int64(len(prior)))","\tn, err := ledgerObservedWrite(lock, raw, len(prior))\n\tn-=len(prior)")
    body=replace_once(body,"\treturn lock.Sync()",'\terr=lock.Sync();if err==nil {observeLedger("synced")};return err')
    return text[:start]+body+text[end:]


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--name", required=True)
    parser.add_argument("--go", required=True)
    parser.add_argument("--disposable-lab", action="store_true")
    parser.add_argument("--mode", choices=["baseline", "fixed"], default="fixed")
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
    for relative in ["scripts/run-sentinel-ledger-bootstrap-crashes.py", "tests/integration/fixtures/bootstrap_publication_probe.go.txt", "tests/integration/test_sentinel_ledger_bootstrap_evidence.py", "docs/plans/SENTINEL-INTERRUPTED-PUBLICATION.md"]:
        path = source / relative
        path.parent.mkdir(parents=True, exist_ok=True)
        shutil.copy2(ROOT / relative, path)
    baseline = {str(p.relative_to(source)): digest(p) for p in sorted(source.rglob("*")) if p.is_file()}
    original_archive = evidence / (args.name + "-original-source.tar.gz")
    with tarfile.open(original_archive, "w:gz") as archive:
        for name in baseline:
            archive.add(source / name, arcname=name)
    packages=["sentinel","spoolslot"] if args.mode=="baseline" else ["spoolpublish"]
    for package in packages:
        path=source/("backend/internal/"+package+"/"+{"sentinel":"capacity_accounting.go","spoolslot":"slot.go","spoolpublish":"bootstrap.go"}[package])
        path.write_text(instrument_legacy(path.read_text(),package) if args.mode=="baseline" else instrument_locked(path.read_text()))
        observer='''package PACKAGE
import("fmt";"os";"syscall")
func observeLedger(phase string){
 if os.Getenv("ATLAS_BOOTSTRAP_PROBE")!="isolated-lab-v1"||"ledger"!=os.Getenv("ATLAS_BOOTSTRAP_TARGET")||phase!=os.Getenv("ATLAS_BOOTSTRAP_PHASE"){return}
 fmt.Println("BOOTSTRAP_PAUSED ledger "+phase)
 if err:=syscall.Kill(os.Getpid(),syscall.SIGSTOP);err!=nil{panic(err)}
 select{}
}
type ledgerWriter interface{ WriteAt([]byte,int64)(int,error) }
func ledgerObservedWrite(file ledgerWriter,raw []byte,initial ...int)(int,error){
 at:=0;if len(initial)>0{at=initial[0]};observeLedger("before_write")
 for _,step:=range []struct{end int;phase string}{{16,"partial_header"},{2048,"first_slot"},{2064,"partial_second_header"},{4096,"written"}}{
  if at>=step.end{continue};n,err:=file.WriteAt(raw[at:step.end],int64(at));at+=n;if err!=nil||at!=step.end{return at,err};observeLedger(step.phase)
 };return at,nil
}
'''.replace("PACKAGE",package)
        (source/("backend/internal/"+package+"/ledger_observer.go")).write_text(observer)
    shutil.copy2(source / "tests/integration/fixtures/bootstrap_publication_probe.go.txt", source / "backend/internal/sentinel/bootstrap_probe_test.go")
    observed = {str(p.relative_to(source)): digest(p) for p in sorted(source.rglob("*")) if p.is_file()}
    manifest = evidence / (args.name + "-source.json")
    manifest.write_text(json.dumps({"baseline": baseline, "observed_overlay": observed}, indent=2) + "\n")
    archive_path = evidence / (args.name + "-source.tar.gz")
    with tarfile.open(archive_path, "w:gz") as archive:
        for name in observed:
            archive.add(source / name, arcname=name)
    report = {"format": "aether/sentinel-ledger-bootstrap-observation/v1", "status": "running", "mode":args.mode, "source_manifest": str(manifest.relative_to(ROOT)), "source_manifest_sha256": digest(manifest), "source_archive": str(archive_path.relative_to(ROOT)), "source_archive_sha256": digest(archive_path), "original_source_archive": str(original_archive.relative_to(ROOT)), "original_source_archive_sha256": digest(original_archive), "cases": [], "commands": [], "errors": [], "scope": "Frozen test-only accounting initialization syscall overlays; no installed/native/store, power-loss or production qualification."}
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
        for family, mode, target, phase in sorted(expected_cases(args.mode)):
            label = "-".join([family, mode, target.replace(".json", ""), phase])
            case_dir = lab / label
            case_dir.mkdir(mode=0o700)
            queue = case_dir / "queue"
            if mode == "recovery":
                kill_at(queue, family, "ledger", "before_write", label + "-seed")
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
            inspect_env = dict(env, ATLAS_BOOTSTRAP_PROBE="isolated-lab-v1", ATLAS_BOOTSTRAP_FAMILY=family, ATLAS_BOOTSTRAP_DIRECTORY=str(inspection), ATLAS_BOOTSTRAP_INSPECT="1")
            command = [str(binary), "-test.run=^TestBootstrapPublicationProbe$", "-test.timeout=20s"]
            log = run(command, label + "-inspection", inspect_env)
            rows = [json.loads(line[len("BOOTSTRAP_INSPECT "):]) for line in log.read_text().splitlines() if line.startswith("BOOTSTRAP_INSPECT ")]
            if len(rows) != 1:
                raise RuntimeError("inspection missing or duplicated")
            result = rows[0]
            if result.get("opened") is False:
                case=dict(family=family,mode=mode,target=target,phase=phase,writer_reaped=True,stopped_state_confirmed=True,failure_exit=-signal.SIGKILL,stopped_files=before,stopped_files_unchanged=snapshot(queue)==before,initial_bytes_preserved=snapshot(inspection)==before,identity_preserved=snapshot(inspection)==before,opened=False,inspection_exit=0,error=result.get("error"),failed_inspection_preserved=snapshot(inspection)==before)
                report["cases"].append(case);save();continue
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
            if args.mode=="fixed":
                initial=base64.b64decode(bundle["locked"],validate=True)
                initial_state=json.loads(initial[20:20+int.from_bytes(initial[16:20],"big")])
                since=initial_state["report"]["since"] if family=="log" else initial_state["since"]
                accounting=result["accounting"]
                counters=[v for k,v in accounting.items() if k.endswith("_lower_bound")]
                case["accounting_initial_preserved"]=(accounting["since"]==since and accounting["unclean_restarts"]=="0" and accounting["uncertain"] is False and len(counters)>0 and all(v=="0" for v in counters))
            report["cases"].append(case)
            save()
        report["scope_passed"] = qualify(report["cases"],args.mode)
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
