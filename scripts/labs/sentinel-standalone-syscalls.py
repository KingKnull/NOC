#!/usr/bin/env python3
"""Fifteen-second filesystem-only trace of an owned standalone API lab.
Raw traces stay private, contain no read/write buffers, and never attach to the
operating API. Tracing affects timing; aggregate spans are not stage wall time.
"""
import argparse
import datetime
import hashlib
import json
import os
from pathlib import Path
import re
import signal
import subprocess
import time

ROOT = Path(__file__).resolve().parents[2]

def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--name', required=True)
    parser.add_argument('--strace', required=True)
    args = parser.parse_args()
    if os.geteuid() == 0 or not re.fullmatch(r'sentinel-standalone-ingest-[0-9]{3}', args.name):
        parser.error('non-root explicitly named standalone lab required')
    lab = ROOT/'.local/atlas-build'/args.name
    runtime = lab/'runtime'
    artifact = ROOT/'artifacts/verification'/(args.name+'-syscalls.json')
    trace = runtime/'api-filesystem-syscalls.trace'
    if artifact.exists() or trace.exists():
        parser.error('existing evidence preserved')
    tracer = Path(args.strace).resolve(strict=True)
    profiles = json.loads((runtime/'standalone-profile.json').read_text())
    pid = profiles[-1]['api_pid']
    binary = lab/'noc-api'
    proc = Path('/proc',str(pid))
    if (proc/'exe').resolve() != binary:
        parser.error('owned API executable does not match')
    initial_stat = (proc/'stat').read_text()
    start_ticks = initial_stat[initial_stat.rindex(') ')+2:].split()[19]
    started = datetime.datetime.now(datetime.timezone.utc).isoformat()
    queue = len(list((runtime/'logs').glob('*.event')))
    command = [str(tracer),'-f','-T','-yy','-e','trace=fsync,fdatasync,flock','-p',str(pid),'-o',str(trace)]
    with (runtime/'syscall-tracer.log').open('xb') as output:
        clock = time.monotonic()
        child = subprocess.Popen(command,stdout=output,stderr=subprocess.STDOUT)
        timed = False
        try:
            code = child.wait(timeout=15)
        except subprocess.TimeoutExpired:
            timed = True
            child.send_signal(signal.SIGINT)
            try:
                code = child.wait(timeout=10)
            except subprocess.TimeoutExpired:
                child.kill(); code = child.wait()
        elapsed = time.monotonic()-clock
    trace.chmod(0o600)
    categories = {}
    parsed = unmatched = 0
    for line in trace.read_text().splitlines():
        match = re.search(r'\b(fsync|fdatasync|flock)\(\d+<([^>]+)>.*\)\s+=\s+(-?\d+).*<([0-9.]+)>$',line)
        if not match:
            if re.search(r'fsync|fdatasync|flock',line): unmatched += 1
            continue
        syscall,path,result,seconds = match.groups()
        if path == str(runtime/'originals') or (path.startswith(str(runtime/'originals')+'/') and Path(path).is_dir()):
            kind = 'log-journal-directory'
        elif path.startswith(str(runtime/'originals')+'/'):
            kind = 'log-journal-file'
        elif path.startswith(str(runtime/'api-samples')):
            kind = 'native-sample-journal'
        else:
            kind = 'other-api-file'
        label = kind+':'+syscall
        row = categories.setdefault(label,{'calls':0,'errors':0,'summed_observed_syscall_seconds':0.0,'max_observed_syscall_seconds':0.0})
        row['calls'] += 1
        row['errors'] += int(result != '0')
        row['summed_observed_syscall_seconds'] += float(seconds)
        row['max_observed_syscall_seconds'] = max(row['max_observed_syscall_seconds'],float(seconds))
        parsed += 1
    final_stat = (proc/'stat').read_text()
    same_process = (proc/'exe').resolve() == binary and final_stat[final_stat.rindex(') ')+2:].split()[19] == start_ticks
    record = {'format':'aether/sentinel-standalone-filesystem-profile/v1','status':'passed' if timed and parsed and same_process else 'failed','scope':'15-second ptrace filesystem-only observer on owned API; affects native timing; no payload/key read/write tracing; summed concurrent syscall spans are not request-stage wall times', 'started_at':started,'finished_at':datetime.datetime.now(datetime.timezone.utc).isoformat(),'elapsed_seconds':elapsed,'api_pid':pid,'api_start_ticks':start_ticks,'same_api_process_after_detach':same_process,'queue_files_at_start':queue,'tracer_exit_code':code,'tracer_sha256':hashlib.sha256(tracer.read_bytes()).hexdigest(),'script_sha256':hashlib.sha256(Path(__file__).read_bytes()).hexdigest(),'private_trace_sha256':hashlib.sha256(trace.read_bytes()).hexdigest(),'parsed_calls':parsed,'unmatched_syscall_lines':unmatched,'categories':categories}
    artifact.write_text(json.dumps(record,indent=2)+'\n')
    print(json.dumps({'status':record['status'],'calls':parsed,'artifact':str(artifact.relative_to(ROOT))}))
    return 0 if record['status']=='passed' else 1

if __name__ == '__main__':
    raise SystemExit(main())
