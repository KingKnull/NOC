#!/usr/bin/env python3
"""Preserve deterministic publication crashes in a source-frozen test-only overlay.

This observes failure/recovery boundaries; it cannot certify uninstrumented production
recovery. Private stopped queues/keys stay in the owned local lab, never archives.
"""
import argparse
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
PHASES = {
    "record": ["before_create", "created", "written", "file_synced", "closed", "before_publish", "linked", "unlinked", "directory_synced"],
    "checkpoint": ["before_create", "created", "written", "file_synced", "closed", "before_publish", "renamed", "directory_synced"],
}
FAMILIES = ["metrics", "software", "logs"]
ANONYMOUS_PHASES = {"record": ["before_create", "created", "written", "file_synced", "before_publish", "linked", "directory_synced", "file_closed"],
                    "checkpoint": PHASES["checkpoint"]}


CHECKPOINT_WRITE_PHASES = ["before_create", "created", "partial_written", "written", "file_synced", "before_publish", "linked", "entry_synced", "file_closed", "before_commit", "renamed", "directory_synced"]
CHECKPOINT_PHASES = {"record": ANONYMOUS_PHASES["record"], "checkpoint": CHECKPOINT_WRITE_PHASES,
                     "repair": CHECKPOINT_WRITE_PHASES, "recover": ["before_commit", "renamed", "directory_synced"],
                     "duplicate": ["before_commit", "duplicate_removed", "directory_synced"],
                     "history": CHECKPOINT_WRITE_PHASES, "history-recover": ["before_commit", "renamed", "directory_synced"]}
TYPED_CHECKPOINT_PHASES = {**CHECKPOINT_PHASES, "ack": CHECKPOINT_WRITE_PHASES,
                          "ack-recover": ["before_commit", "renamed", "directory_synced"],
                          "ack-cleanup": ["before_ack_unlink", "ack_unlinked", "ack_directory_synced"]}


def checkpoint_tuples():
    return {(f, t, p) for f in ["metrics", "software"]
            for t, phases in (CHECKPOINT_PHASES if f == "metrics" else TYPED_CHECKPOINT_PHASES).items() for p in phases}


def checkpoint_expected(target, phase):
    before_link = phase in {"before_create", "created", "partial_written", "written", "file_synced", "before_publish"}
    ack = target.startswith("ack") and not (target == "ack" and before_link)
    return (1 if target == "record" and before_link else 2) - int(ack), int(ack)


def qualify_checkpoints(cases):
    required = checkpoint_tuples()
    if len(cases) != len(required):
        return False
    seen = set()
    for c in cases:
        key = c.get("family"), c.get("target"), c.get("phase")
        if key not in required or key in seen:
            return False
        seen.add(key)
        events, ack = checkpoint_expected(key[1], key[2])
        if not all(c.get(k) is True for k in ["stopped_state_confirmed", "writer_reaped", "stopped_originals_unchanged",
                "unacknowledged_originals_preserved", "acknowledged_head_reconciled", "producer_preserved", "restart_stable", "history_authorized", "opened"]):
            return False
        if (c.get("failure_signal") != "SIGKILL" or c.get("inspection_exit") != 0 or c.get("events") != events
                or c.get("last_acknowledged") != ack or c.get("next_sequence") != (2 if key[1] == "record" and events == 1 else 3)):
            return False
    return seen == required


LOG_PHASES = {**CHECKPOINT_PHASES, "begin": CHECKPOINT_WRITE_PHASES,
              "begin-recover": ["before_commit", "renamed", "directory_synced"],
              "ack": ["before_ack_unlink", "ack_unlinked", "ack_directory_synced"]}


def log_tuples():
    return {(f, t, p) for f in ["logs-file", "logs-journal"] for t, phases in LOG_PHASES.items() for p in phases}


def log_expected(target, phase):
    before_link = phase in {"before_create", "created", "partial_written", "written", "file_synced", "before_publish"}
    return 1 if target == "record" and before_link or target == "ack" and phase != "before_ack_unlink" else 2


def qualify_logs(cases):
    required = log_tuples()
    if len(cases) != len(required):
        return False
    seen = set()
    for c in cases:
        key = c.get("family"), c.get("target"), c.get("phase")
        if key not in required or key in seen:
            return False
        seen.add(key)
        if not all(c.get(k) is True for k in ["stopped_state_confirmed", "writer_reaped", "stopped_originals_unchanged",
                "unacknowledged_originals_preserved", "producer_preserved", "restart_stable", "history_authorized",
                "cursor_progress_validated", "ack_boundary_validated", "opened"]):
            return False
        if c.get("failure_signal") != "SIGKILL" or c.get("inspection_exit") != 0 or c.get("events") != log_expected(key[1], key[2]):
            return False
    return seen == required


def digest(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def baseline_opens(target, phase):
    return phase == "before_create" or phase in {"unlinked", "renamed", "directory_synced"}


def qualify_baseline(cases):
    return qualify_observations(cases, FAMILIES, PHASES, baseline_opens)


def qualify_anonymous_records(cases):
    return qualify_observations(cases, ["metrics", "software"], ANONYMOUS_PHASES,
                                lambda target, phase: target == "record" or baseline_opens(target, phase))


def qualify_observations(cases, families, phases, opens):
    required = {(f, target, phase) for f in families for target, names in phases.items() for phase in names}
    if len(cases) != len(required):
        return False
    seen = set()
    for c in cases:
        key = (c.get("family"), c.get("target"), c.get("phase"))
        if key not in required or key in seen:
            return False
        seen.add(key)
        if not all(c.get(k) is True for k in ["stopped_state_confirmed", "writer_reaped", "stopped_originals_unchanged", "first_admitted_original_preserved"]):
            return False
        expected = opens(key[1], key[2])
        if c.get("failure_signal") != "SIGKILL" or c.get("inspection_exit") != 0 or c.get("opened") is not expected:
            return False
        if not expected and (not c.get("error") or c.get("failed_inspection_preserved") is not True):
            return False
    return seen == required


def replace_once(text, old, new):
    if text.count(old) != 1:
        raise ValueError("publication source boundary changed; inspect before instrumenting")
    return text.replace(old, new, 1)


def instrument_private(text):
    start = text.index("func atomicPrivateWrite(")
    end = text.index("\nfunc linkAt(", start)
    body = text[start:end]
    boundaries = [
        ('\tf, err := openAt(directory, temp,', '\tobservePublication(name, "before_create")\n\tf, err := openAt(directory, temp,'),
        ('\tn, err := f.Write(raw)', '\tobservePublication(name, "created")\n\tn, err := f.Write(raw)'),
        ('\tif err == nil {\n\t\terr = f.Sync()\n\t}', '\tif err == nil {\n\t\tobservePublication(name, "written")\n\t\terr = f.Sync()\n\t\tif err == nil { observePublication(name, "file_synced") }\n\t}'),
        ('\tif replace {\n', '\tobservePublication(name, "closed")\n\tobservePublication(name, "before_publish")\n\tif replace {\n'),
        ('\t\terr = syscall.Renameat(int(directory.Fd()), temp, int(directory.Fd()), name)', '\t\terr = syscall.Renameat(int(directory.Fd()), temp, int(directory.Fd()), name)\n\t\tif err == nil { observePublication(name, "renamed") }'),
        ('\t\terr = linkAt(int(directory.Fd()), temp, name)', '\t\terr = linkAt(int(directory.Fd()), temp, name)\n\t\tif err == nil { observePublication(name, "linked") }'),
        ('\t\t\terr = syscall.Unlinkat(int(directory.Fd()), temp)', '\t\t\terr = syscall.Unlinkat(int(directory.Fd()), temp)\n\t\t\tif err == nil { observePublication(name, "unlinked") }'),
        ('\treturn directory.Sync()', '\terr = directory.Sync()\n\tif err == nil { observePublication(name, "directory_synced") }\n\treturn err'),
    ]
    for old, new in boundaries:
        body = replace_once(body, old, new)
    return text[:start] + body + text[end:]


def instrument_logs(text):
    start = text.index("func publish(")
    end = text.index("\nfunc (s *Store) save(", start)
    body = text[start:end]
    boundaries = [
        ('\ttemp, err := os.CreateTemp(', '\tobserveLogPublication(path, "before_create")\n\ttemp, err := os.CreateTemp('),
        ('\tif err = temp.Chmod(0600);', '\tobserveLogPublication(path, "created")\n\tif err = temp.Chmod(0600);'),
        ('\t\t_, err = temp.Write(raw)', '\t\t_, err = temp.Write(raw)\n\t\tif err == nil { observeLogPublication(path, "written") }'),
        ('\t\terr = temp.Sync()', '\t\terr = temp.Sync()\n\t\tif err == nil { observeLogPublication(path, "file_synced") }'),
        ('\tif exclusive {\n\t\terr = os.Link(', '\tobserveLogPublication(path, "closed")\n\tobserveLogPublication(path, "before_publish")\n\tif exclusive {\n\t\terr = os.Link('),
        ('\t\terr = os.Link(tmp, path)', '\t\terr = os.Link(tmp, path)\n\t\tif err == nil { observeLogPublication(path, "linked") }'),
        ('\t\terr = os.Rename(tmp, path)', '\t\terr = os.Rename(tmp, path)\n\t\tif err == nil { observeLogPublication(path, "renamed") }'),
        ('\t\tif err = os.Remove(tmp); err != nil {\n\t\t\treturn err\n\t\t}', '\t\tif err = os.Remove(tmp); err != nil {\n\t\t\treturn err\n\t\t}\n\t\tobserveLogPublication(path, "unlinked")'),
        ('\treturn syncDir(dir)', '\terr = syncDir(dir)\n\tif err == nil { observeLogPublication(path, "directory_synced") }\n\treturn err'),
    ]
    for old, new in boundaries:
        body = replace_once(body, old, new)
    return text[:start] + body + text[end:]


def instrument_anonymous(text):
    start = text.index("func anonymousPrivateWrite(")
    end = text.index("\n// /proc/self/fd", start)
    body = text[start:end]
    boundaries = [
        ('\tf, err := spoolpublish.OpenAnonymous(directory)', '\tobservePublication(name, "before_create")\n\tf, err := spoolpublish.OpenAnonymous(directory)'),
        ('\tn, err := f.Write(raw)', '\tobservePublication(name, "created")\n\tn, err := f.Write(raw)'),
        ('\tif err = f.Sync();', '\tobservePublication(name, "written")\n\tif err = f.Sync();'),
        ('\tif err = linkAnonymousAt(f, directory, name);', '\tobservePublication(name, "file_synced")\n\tobservePublication(name, "before_publish")\n\tif err = linkAnonymousAt(f, directory, name);'),
        ('\tif err = directory.Sync();', '\tobservePublication(name, "linked")\n\tif err = directory.Sync();'),
        ('\treturn f.Close()', '\tobservePublication(name, "directory_synced")\n\terr = f.Close()\n\tif err == nil { observePublication(name, "file_closed") }\n\treturn err'),
    ]
    for old, new in boundaries:
        body = replace_once(body, old, new)
    return text[:start] + body + text[end:]


def instrument_checkpoint(text):
    start = text.index("func Prepare(")
    end = text.index("\n// Commit", start)
    body = text[start:end]
    for old, new in [
        ('\tf, err := OpenAnonymous(directory)', '\tobservePublication(target, "before_create")\n\tf, err := OpenAnonymous(directory)'),
        ('\tn, err := f.Write(raw)', '\tobservePublication(target, "created")\n\tfirst, err := f.Write(raw[:len(raw)/2])\n\tif err != nil || first != len(raw)/2 { return nil, io.ErrShortWrite }\n\tobservePublication(target, "partial_written")\n\tn, err := f.Write(raw[len(raw)/2:])\n\tn += first'),
        ('\tif err = f.Sync();', '\tobservePublication(target, "written")\n\tif err = f.Sync();'),
        ('\tif err = LinkAnonymous(f, directory, name);', '\tobservePublication(target, "file_synced")\n\tobservePublication(target, "before_publish")\n\tif err = LinkAnonymous(f, directory, name);'),
        ('\tif err = directory.Sync();', '\tobservePublication(target, "linked")\n\tif err = directory.Sync();'),
        ('\tif err = f.Close();', '\tobservePublication(target, "entry_synced")\n\tif err = f.Close();'),
        ('\treturn &Candidate{', '\tobservePublication(target, "file_closed")\n\treturn &Candidate{'),
    ]:
        body = replace_once(body, old, new)
    text = text[:start] + body + text[end:]
    start = text.index("func (c *Candidate) Commit()")
    end = text.index("\nfunc Replace(", start)
    body = text[start:end]
    body = replace_once(body, '\tif verified.duplicate {', '\tobservePublication(c.target, "before_commit")\n\tif verified.duplicate {')
    body = replace_once(body, '\treturn c.directory.Sync()', '\tif verified.duplicate { observePublication(c.target, "duplicate_removed") } else { observePublication(c.target, "renamed") }\n\terr = c.directory.Sync()\n\tif err == nil { observePublication(c.target, "directory_synced") }\n\treturn err')
    return text[:start] + body + text[end:]


def instrument_ack_cleanup(text):
    start = text.index("\tif acknowledged != nil {")
    end = text.index("\n\tif err = q.rebind(", start)
    body = text[start:end]
    body = replace_once(body, '\t\tif err = syscall.Unlinkat(', '\t\tobservePublication("state.json", "before_ack_unlink")\n\t\tif err = syscall.Unlinkat(')
    body = replace_once(body, '\t\tif err = dir.Sync();', '\t\tobservePublication("state.json", "ack_unlinked")\n\t\tif err = dir.Sync();')
    body = replace_once(body, '\n\t}', '\n\t\tobservePublication("state.json", "ack_directory_synced")\n\t}')
    return text[:start] + body + text[end:]


def instrument_log_anonymous(text):
    start = text.index("func (s *Store) publishRecord(")
    end = text.index("\nfunc hashField(", start)
    body = text[start:end]
    for old, new in [
        ('\tf, err := spoolpublish.OpenAnonymous(s.directory)', '\tobserveLogPublication(name, "before_create")\n\tf, err := spoolpublish.OpenAnonymous(s.directory)'),
        ('\tn, err := f.Write(raw)', '\tobserveLogPublication(name, "created")\n\tn, err := f.Write(raw)'),
        ('\tif err = f.Sync();', '\tobserveLogPublication(name, "written")\n\tif err = f.Sync();'),
        ('\tif err = spoolpublish.LinkAnonymous(f, s.directory, name);', '\tobserveLogPublication(name, "file_synced")\n\tobserveLogPublication(name, "before_publish")\n\tif err = spoolpublish.LinkAnonymous(f, s.directory, name);'),
        ('\tif err = s.directory.Sync();', '\tobserveLogPublication(name, "linked")\n\tif err = s.directory.Sync();'),
        ('\treturn f.Close()', '\tobserveLogPublication(name, "directory_synced")\n\terr = f.Close()\n\tif err == nil { observeLogPublication(name, "file_closed") }\n\treturn err'),
    ]:
        body = replace_once(body, old, new)
    return text[:start] + body + text[end:]


def instrument_log_ack(text):
    start = text.index("func (s *Store) Acknowledge(")
    end = text.index("\nfunc (s *Store) Stats(", start)
    body = text[start:end]
    body = replace_once(body, '\tif err := syscall.Unlinkat(', '\tobserveLogPublication("state.json", "before_ack_unlink")\n\tif err := syscall.Unlinkat(')
    body = replace_once(body, '\tif err := s.directory.Sync();', '\tobserveLogPublication("state.json", "ack_unlinked")\n\tif err := s.directory.Sync();')
    body = replace_once(body, '\ts.bytes -= s.sizes[id]', '\tobserveLogPublication("state.json", "ack_directory_synced")\n\ts.bytes -= s.sizes[id]')
    return text[:start] + body + text[end:]


def snapshot_files(directory):
    result = {}
    for path in sorted(directory.iterdir()):
        info = path.lstat()
        if not stat.S_ISREG(info.st_mode):
            raise ValueError("unexpected private spool entry")
        result[path.name] = {"sha256": digest(path), "bytes": info.st_size, "links": info.st_nlink}
    return result


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--name", required=True)
    parser.add_argument("--go", required=True)
    parser.add_argument("--disposable-lab", action="store_true")
    parser.add_argument("--mode", choices=["baseline", "anonymous-records", "checkpoint-recovery", "log-recovery"], default="baseline")
    args = parser.parse_args()
    if not args.disposable_lab or os.geteuid() == 0 or not re.fullmatch(r"[a-z0-9][a-z0-9-]{0,90}", args.name):
        parser.error("explicit owned non-root disposable lab and safe unique name required")
    lab = ROOT / ".local/atlas-build" / args.name
    evidence = ROOT / "artifacts/verification"
    record = evidence / (args.name + ".json")
    if lab.exists() or record.exists():
        parser.error("existing lab/evidence preserved; use another name")
    lab.mkdir(mode=0o700)
    source = lab / "source"
    shutil.copytree(ROOT / "backend", source / "backend", ignore=shutil.ignore_patterns(".local", "__pycache__"))
    for relative in ["scripts/run-sentinel-publication-crashes.py", "tests/integration/test_sentinel_publication_evidence.py",
                     "tests/integration/fixtures/sentinel_publication_probe.go.txt", "tests/integration/fixtures/log_publication_probe.go.txt",
                     "tests/integration/fixtures/checkpoint_publication_probe.go.txt", "tests/integration/test_sentinel_checkpoint_evidence.py",
                     "tests/integration/fixtures/log_checkpoint_publication_probe.go.txt", "tests/integration/test_sentinel_log_publication_evidence.py",
                     "docs/plans/SENTINEL-INTERRUPTED-PUBLICATION.md"]:
        target = source / relative
        target.parent.mkdir(parents=True, exist_ok=True)
        shutil.copy2(ROOT / relative, target)
    paths = sorted(p for p in source.rglob("*") if p.is_file())
    baseline = {str(p.relative_to(source)): digest(p) for p in paths}
    for relative, transformer in [("backend/internal/sentinel/private_io.go", instrument_private), ("backend/internal/logcollector/store.go", instrument_logs)]:
        path = source / relative
        path.write_text(transformer(path.read_text()))
    if args.mode in ["anonymous-records", "checkpoint-recovery", "log-recovery"]:
        path = source / "backend/internal/sentinel/anonymous_publication.go"
        path.write_text(instrument_anonymous(path.read_text()))
    if args.mode in ["checkpoint-recovery", "log-recovery"]:
        path = source / "backend/internal/spoolpublish/publication.go"
        path.write_text(instrument_checkpoint(path.read_text()))
        path = source / "backend/internal/sentinel/records_outbox.go"
        path.write_text(instrument_ack_cleanup(path.read_text()))
    if args.mode == "log-recovery":
        path = source / "backend/internal/logcollector/publication.go"
        path.write_text(instrument_log_anonymous(path.read_text()))
        path = source / "backend/internal/logcollector/store.go"
        path.write_text(instrument_log_ack(path.read_text()))
    for package, fixture in [("sentinel", "checkpoint" if args.mode == "checkpoint-recovery" else "sentinel"), ("logcollector", "log_checkpoint" if args.mode == "log-recovery" else "log")]:
        shutil.copy2(source / f"tests/integration/fixtures/{fixture}_publication_probe.go.txt", source / f"backend/internal/{package}/publication_probe_test.go")
        # The observer must also compile when the other probe imports this
        # package as a dependency. It exists only in the isolated overlay.
        observer = '''package PACKAGE
import ("encoding/json";"fmt";"os";"path/filepath";"strings";"syscall")
func publicationProbeEmit(kind string,value any) {raw,_:=json.Marshal(value);fmt.Println("PUBLICATION_"+kind+" "+string(raw))}
func OBSERVER(path,phase string) {
 if os.Getenv("ATLAS_PUBLICATION_ARMED")!="1" || phase!=os.Getenv("ATLAS_PUBLICATION_PHASE") {return}
 name:=filepath.Base(path);checkpoint:=os.Getenv("ATLAS_PUBLICATION_TARGET")!="record"
 if checkpoint!=(name=="state.json") {return}
 if !checkpoint && !strings.HasSuffix(name,".sample") && !strings.HasSuffix(name,".record") && !strings.HasSuffix(name,".event") {return}
 publicationProbeEmit("PAUSED",map[string]any{"target":name,"phase":phase})
 if err:=syscall.Kill(os.Getpid(),syscall.SIGSTOP);err!=nil {panic(err)}
 // Kill returns before group-stop delivery on some schedules. Park without
 // unwinding writer defers; only the parent may kill/reap this owned process.
 select {}
}
'''.replace("PACKAGE", package).replace("OBSERVER", "observeLogPublication" if package == "logcollector" else "observePublication")
        (source / f"backend/internal/{package}/publication_observer.go").write_text(observer)
    if args.mode in ["checkpoint-recovery", "log-recovery"]:
        (source / "backend/internal/spoolpublish/publication_observer.go").write_text(observer.replace("package logcollector", "package spoolpublish").replace("observeLogPublication", "observePublication"))
    paths = sorted(p for p in source.rglob("*") if p.is_file())
    observed = {str(p.relative_to(source)): digest(p) for p in paths}
    manifest = evidence / (args.name + "-source.json")
    manifest.write_text(json.dumps({"baseline": baseline, "observed_overlay": observed}, indent=2) + "\n")
    archive_path = evidence / (args.name + "-source.tar.gz")
    with tarfile.open(archive_path, "w:gz") as archive:
        for p in paths:
            archive.add(p, arcname=str(p.relative_to(source)))
    report = {"format": "aether/sentinel-publication-observation/v1", "mode": args.mode,
              "scope": "Test-only source overlay at existing syscalls; private stopped/copy spools retained locally; not installed/native/store or production qualification",
              "source_manifest": str(manifest.relative_to(ROOT)), "source_manifest_sha256": digest(manifest),
              "source_archive": str(archive_path.relative_to(ROOT)), "source_archive_sha256": digest(archive_path),
              "commands": [], "cases": [], "errors": [], "status": "running"}
    save = lambda: record.write_text(json.dumps(report, indent=2) + "\n")
    save()
    scratch = lab / "scratch"
    scratch.mkdir(mode=0o700)
    env = {k: v for k, v in os.environ.items() if not k.startswith(("ATLAS_PUBLICATION_", "NOC_TEST_"))}
    env.update(TMPDIR=str(scratch), GOTMPDIR=str(scratch), GOTOOLCHAIN="local",
               GOCACHE=str(ROOT / ".local/atlas-build/go-cache"), GORACE="atexit_sleep_ms=0")
    def command(command, label, child_env=env):
        log = evidence / (args.name + "-" + label + ".log")
        timeout = False
        with log.open("x") as output:
            child = subprocess.Popen(command, cwd=source / "backend", env=child_env, stdout=output, stderr=subprocess.STDOUT, start_new_session=True)
            try:
                code = child.wait(timeout=120)
            except subprocess.TimeoutExpired:
                timeout = True
                os.killpg(child.pid, signal.SIGKILL)
                code = child.wait()
        report["commands"].append({"command": command, "exit_code": code, "timed_out": timeout,
                                   "child_reaped": True, "log": str(log.relative_to(ROOT)), "log_sha256": digest(log)})
        save()
        if code:
            raise RuntimeError("command failed: " + label)
        return log
    try:
        command([args.go, "version"], "toolchain")
        binaries = {}
        for package in (["sentinel"] if args.mode == "checkpoint-recovery" else ["logcollector"] if args.mode == "log-recovery" else ["sentinel", "logcollector"]):
            binary = lab / (package + ".test")
            command([args.go, "test", "-c", "-race", "-o", str(binary), "./internal/" + package], "build-" + package)
            binaries[package] = binary
        families = FAMILIES if args.mode == "baseline" else ["logs-file", "logs-journal"] if args.mode == "log-recovery" else ["metrics", "software"]
        phase_map = PHASES if args.mode == "baseline" else ANONYMOUS_PHASES
        for family in families:
            if args.mode == "checkpoint-recovery":
                phase_map = CHECKPOINT_PHASES if family == "metrics" else TYPED_CHECKPOINT_PHASES
            if args.mode == "log-recovery":
                phase_map = LOG_PHASES
            for target, phases in phase_map.items():
                for phase in phases:
                    label = family + "-" + target + "-" + phase
                    case_dir = scratch / label
                    case_dir.mkdir(mode=0o700)
                    queue = case_dir / "queue"
                    queue.mkdir(mode=0o700)
                    binary = binaries["logcollector" if family.startswith("logs") else "sentinel"]
                    case_env = dict(env, ATLAS_PUBLICATION_PROBE="isolated-lab-v1", ATLAS_PUBLICATION_DIRECTORY=str(queue),
                                    ATLAS_PUBLICATION_FAMILY=family, ATLAS_PUBLICATION_TARGET=target, ATLAS_PUBLICATION_PHASE=phase)
                    child = subprocess.Popen([str(binary), "-test.run=^TestPublicationBoundaryProbe$", "-test.timeout=20s"],
                                             env=case_env, stdout=subprocess.PIPE, stderr=subprocess.STDOUT, start_new_session=True)
                    log_path = evidence / (args.name + "-" + label + "-writer.log")
                    ready = paused = None
                    raw_output = b""
                    try:
                        deadline = time.monotonic() + 15
                        while time.monotonic() < deadline and paused is None:
                            if not select.select([child.stdout], [], [], .1)[0]:
                                continue
                            chunk = os.read(child.stdout.fileno(), 8192)
                            if not chunk:
                                raise RuntimeError("probe terminated before selected boundary")
                            raw_output += chunk
                            for line in raw_output.splitlines():
                                if line.startswith(b"PUBLICATION_READY "):
                                    ready = json.loads(line[len(b"PUBLICATION_READY "):])
                                if line.startswith(b"PUBLICATION_PAUSED "):
                                    paused = json.loads(line[len(b"PUBLICATION_PAUSED "):])
                        if ready is None or paused is None or paused["phase"] != phase:
                            raise RuntimeError("complete readiness/stopped boundary observation missing")
                        stopped = False
                        while time.monotonic() < deadline:
                            text = (Path("/proc") / str(child.pid) / "status").read_text()
                            if re.search(r"^State:\s+T", text, re.M):
                                stopped = True
                                break
                            time.sleep(.01)
                        if not stopped:
                            raise RuntimeError("stopped process state not confirmed")
                        before = snapshot_files(queue)
                        os.killpg(child.pid, signal.SIGKILL)
                        code = child.wait(timeout=5)
                        raw_output += child.stdout.read()
                        if code != -signal.SIGKILL:
                            raise RuntimeError("writer did not terminate by SIGKILL")
                    finally:
                        if child.poll() is None:
                            os.killpg(child.pid, signal.SIGKILL)
                            child.wait(timeout=5)
                        child.stdout.close()
                        log_path.write_bytes(raw_output)
                    inspection = case_dir / "inspection"
                    shutil.copytree(queue, inspection)
                    copied = snapshot_files(inspection)
                    inspect_env = dict(case_env, ATLAS_PUBLICATION_DIRECTORY=str(inspection), ATLAS_PUBLICATION_INSPECT="1")
                    log = command([str(binary), "-test.run=^TestPublicationBoundaryProbe$", "-test.timeout=20s"], label + "-inspection", inspect_env)
                    observations = [json.loads(line[len("PUBLICATION_INSPECT "):]) for line in log.read_text().splitlines() if line.startswith("PUBLICATION_INSPECT ")]
                    if len(observations) != 1:
                        raise RuntimeError("inspection observation missing/duplicated")
                    result = observations[0]
                    final_originals = snapshot_files(queue)
                    opened = result.get("opened") is True
                    first_name = next((n for n in before if n.endswith((".sample", ".record", ".event"))), None)
                    preserved = first_name is not None and final_originals.get(first_name) == before[first_name]
                    if opened and args.mode not in ["checkpoint-recovery", "log-recovery"]:
                        preserved = preserved and result["first_original_sha256"] == ready["first_original_sha256"] and result["producer_id"] == ready["producer_id"]
                        before_link = phase in {"before_create", "created", "written", "file_synced", "before_publish"}
                        expected_events = 1 if target == "record" and (phase == "before_create" or args.mode == "anonymous-records" and before_link) else 2
                        if result.get("events") != expected_events:
                            raise RuntimeError("reopened retained event count differs: " + label)
                    case = dict(result, family=family, target=target, phase=phase, stopped_state_confirmed=stopped,
                                failure_signal="SIGKILL", writer_reaped=True, inspection_exit=0,
                                stopped_originals_unchanged=before == final_originals,
                                first_admitted_original_preserved=preserved,
                                failed_inspection_preserved=opened or copied == snapshot_files(inspection),
                                stopped_files=before, private_lab=str(case_dir.relative_to(ROOT)),
                                writer_log=str(log_path.relative_to(ROOT)), writer_log_sha256=digest(log_path))
                    if args.mode == "checkpoint-recovery":
                        events, ack = checkpoint_expected(target, phase)
                        expected = dict(ready["pending_sha256"])
                        if target in ["record", "checkpoint"] and events == 2:
                            # The second original was published after READY.
                            second = "00000000000000000002" + (".sample" if family == "metrics" else ".record")
                            if second not in before or result.get("pending_sha256", {}).get("2") is None:
                                raise RuntimeError("published second original missing")
                            expected["2"] = result["pending_sha256"]["2"]
                        if ack:
                            expected.pop("1")
                        case["unacknowledged_originals_preserved"] = result.get("pending_sha256") == expected
                        case["acknowledged_head_reconciled"] = (result.get("last_acknowledged") == ack
                            and (not ack or result.get("last_receipt") == ready.get("expected_receipt")))
                        case["producer_preserved"] = result.get("producer_id") == ready["producer_id"]
                        case["history_authorized"] = result.get("certificate_sha256") == ("b" * 64 if target.startswith("history") else "a" * 64)
                        # A second normal open must preserve sequence, receipt,
                        # exact ciphertext and eliminate no pending originals.
                        again = command([str(binary), "-test.run=^TestPublicationBoundaryProbe$", "-test.timeout=20s"], label + "-restart", inspect_env)
                        rows = [json.loads(line[len("PUBLICATION_INSPECT "):]) for line in again.read_text().splitlines() if line.startswith("PUBLICATION_INSPECT ")]
                        case["restart_stable"] = rows == [result]
                        suffix = ".sample" if family == "metrics" else ".record"
                        for n, value in before.items():
                            if n.endswith(suffix) and (not ack or not n.startswith("00000000000000000001")):
                                case["unacknowledged_originals_preserved"] &= snapshot_files(inspection).get(n) == value
                    if args.mode == "log-recovery":
                        count = log_expected(target, phase)
                        expected = dict(ready["pending_sha256"])
                        if target in ["record", "checkpoint"] and count == 2:
                            reported = result.get("pending_sha256", {})
                            extra = set(reported) - set(expected)
                            if len(extra) != 1:
                                raise RuntimeError("published log occurrence missing/duplicated")
                            for event_id in extra:
                                if event_id + ".event" not in before:
                                    raise RuntimeError("reported log original not retained")
                                expected[event_id] = reported[event_id]
                        acknowledged = target == "ack" and phase != "before_ack_unlink"
                        if acknowledged:
                            expected.pop(ready["ack_event_id"])
                        case["unacknowledged_originals_preserved"] = result.get("pending_sha256") == expected
                        after = snapshot_files(inspection)
                        for name, value in before.items():
                            if name.endswith(".event") and (not acknowledged or name != ready["ack_event_id"] + ".event"):
                                case["unacknowledged_originals_preserved"] &= after.get(name) == value
                        case["ack_boundary_validated"] = (not acknowledged or ready["ack_event_id"] not in result.get("pending_sha256", {}))
                        case["producer_preserved"] = result.get("producer_id") == ready["producer_id"]
                        case["history_authorized"] = result.get("certificate_sha256") == ("c" * 64 if target.startswith("history") else "a" * 64)
                        positions = json.loads(json.dumps(ready["positions"]))
                        active = dict(ready["active"])
                        before_link = phase in {"before_create", "created", "partial_written", "written", "file_synced", "before_publish"}
                        if target in ["record", "checkpoint"] and count == 2:
                            generation = next(iter(positions))
                            positions[generation]["offset"] = 8 if family == "logs-file" else 2
                            if family == "logs-journal":
                                positions[generation]["cursor"] = "cursor2"
                        if target == "begin-recover" or target == "begin" and not before_link:
                            proposed = ready["begin_position"]
                            old = active[proposed["input_id"]]
                            positions[old]["superseded"] = True
                            positions[proposed["generation"]] = proposed
                            active[proposed["input_id"]] = proposed["generation"]
                        case["cursor_progress_validated"] = result.get("positions") == positions and result.get("active") == active
                        again = command([str(binary), "-test.run=^TestPublicationBoundaryProbe$", "-test.timeout=20s"], label + "-restart", inspect_env)
                        rows = [json.loads(line[len("PUBLICATION_INSPECT "):]) for line in again.read_text().splitlines() if line.startswith("PUBLICATION_INSPECT ")]
                        case["restart_stable"] = rows == [result]
                    report["cases"].append(case)
                    save()
            print(json.dumps({"family": family, "cases_observed": sum(c['family']==family for c in report['cases'])}), flush=True)
        report["observations_verified"] = (qualify_baseline(report["cases"]) if args.mode == "baseline"
                                            else qualify_anonymous_records(report["cases"]) if args.mode == "anonymous-records"
                                            else qualify_checkpoints(report["cases"]) if args.mode == "checkpoint-recovery"
                                            else qualify_logs(report["cases"]))
        report["baseline_reproduced"] = args.mode == "baseline" and report["observations_verified"]
    except Exception as e:
        report["errors"].append(str(e))
    report.update(status="finished", source_unchanged=observed == {str(p.relative_to(source)): digest(p) for p in paths},
                  working_tree_baseline_matches=all((ROOT/p).is_file() and digest(ROOT/p)==h for p,h in baseline.items()),
                  private_stopped_state_retained=True, keys_not_exported=True)
    report["exit_code"] = 0 if report.get("observations_verified") and not report["errors"] and report["source_unchanged"] and report["working_tree_baseline_matches"] else 1
    save()
    print(json.dumps({k: report[k] for k in ["exit_code", "errors", "source_unchanged", "private_stopped_state_retained"]}))
    return report["exit_code"]


if __name__ == "__main__":
    raise SystemExit(main())
