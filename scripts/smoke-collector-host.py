#!/usr/bin/env python3
"""Installed Telegraf managed-fence exercise with deterministic input/failing exec sink.

No systemd, real device/HTTP/store, API authorization, spool repair or release.
"""
from collections import Counter
import argparse
from datetime import datetime, timezone
import hashlib
import importlib.util
import json
import os
from pathlib import Path
import signal
import subprocess
import sys
import tarfile
import tempfile
import time
import tomllib
import uuid

ROOT = Path(__file__).resolve().parents[1]
spec = importlib.util.spec_from_file_location('host_smoke_wait', ROOT/'scripts/smoke-telegraf-buffer.py')
helpers = importlib.util.module_from_spec(spec)
spec.loader.exec_module(helpers)


def exercise(binary, approved, decoder, folder, orphan):
    folder.mkdir(mode=0o700)
    original_spool = Path(tomllib.loads(approved)['agent']['buffer_directory'])
    spool = folder/'buffer'/original_spool.parent.name/original_spool.name
    spool.mkdir(mode=0o700, parents=True)
    control = folder/'control'
    fixture, sink, config, failure, log = [folder/name for name in ('input.lp','sink.py','reviewed.conf','failed.json','host.log')]
    prefix = approved.split('[[inputs.',1)[0]
    prefix = prefix.replace('interval = "60s"','interval = "1h"').replace('flush_interval = "10s"','flush_interval = "200ms"')
    prefix = prefix.replace(json.dumps(str(original_spool)),json.dumps(str(spool)))
    prefix += '  round_interval = false\n'
    sink.write_text('''import json,os,sys
from pathlib import Path
raw=json.loads(sys.stdin.read())
target=Path(sys.argv[1]);temporary=target.with_suffix('.tmp')
with temporary.open('w') as output:
    json.dump(raw,output);output.flush();os.fsync(output.fileno())
temporary.replace(target)
sys.exit(75)
''')
    config.write_text(prefix+f'''\n[[inputs.file]]
  files = [{json.dumps(str(fixture))}]
  data_format = "influx"
[[outputs.exec]]
  command = [{json.dumps(sys.executable)}, {json.dumps(str(sink))}, {json.dumps(str(failure))}]
  timeout = "2s"
  use_batch_format = true
  data_format = "json"
  json_timestamp_units = "1ns"
''')
    config.chmod(0o600)
    clock = (time.time_ns()//1_000_000_000-2)*1_000_000_000
    fixture.write_text(f'cpu,host=managed-qualification,cpu=cpu-total usage_idle=75.25 {clock}\ninternal_agent metrics_gathered=2i {clock}\n')
    digest = hashlib.sha256(config.read_bytes()).hexdigest()
    binary_digest = hashlib.sha256(binary.read_bytes()).hexdigest()
    decoder_digest = hashlib.sha256(decoder.read_bytes()).hexdigest()
    base = [sys.executable,str(ROOT/'scripts/collector-host.py')]
    binding = ['--config',str(config),'--collector',spool.parent.name,'--revision',spool.name,
               '--configuration-sha256',digest,'--control-root',str(control)]
    launch = base+['run']+binding+['--binary',str(binary),'--binary-sha256',binary_digest]
    process = child_pidfd = None
    def operation(name, extra=()):
        result = subprocess.run(base+[name]+binding+list(extra),capture_output=True,text=True,timeout=40)
        assert result.returncode == 0, name+': '+result.stderr
        return json.loads(result.stdout)
    with log.open('w') as output:
        try:
            process = subprocess.Popen(launch,stdout=output,stderr=output,start_new_session=True,umask=0o077)
            def gathered():
                state = control/spool.parent.name/'running.json'
                if not failure.exists() or not state.exists():return None
                try:
                    record = json.loads(state.read_text())
                    raw = json.loads(failure.read_text())
                except json.JSONDecodeError:return None
                return (record,raw) if record['broker_pid']==process.pid else None
            record, before = helpers.wait_for(process,gathered,log)
            assert len(before['metrics'])==2 and {metric['timestamp'] for metric in before['metrics']}=={clock}
            child_pidfd = os.pidfd_open(record['child_pid'])
            inherited = os.stat(f"/proc/{record['child_pid']}/fd/{record['child_lease_fd']}")
            assert [inherited.st_dev,inherited.st_ino]==record['locks']['lease.lock']
            if orphan:
                process.kill();process.wait(timeout=5)
                assert process.returncode == -signal.SIGKILL
            status_before = operation('status')
            assert not status_before['managed_lease_available']
            concurrent = subprocess.run(launch,capture_output=True,text=True,timeout=15)
            assert concurrent.returncode==2 and 'collector_already_managed' in concurrent.stderr
            repair = str(uuid.uuid4())
            observation = operation('fence',['--repair-id',repair])
            process.wait(timeout=8)
            assert observation['managed_lease_exclusive'] and observation['global_source_quiescence']=='unverified'
            intent = control/spool.parent.name/'fence.json'
            fence_bytes = intent.read_bytes()
            retry = operation('fence',['--repair-id',repair])
            assert retry['fence_nonce']==observation['fence_nonce'] and intent.read_bytes()==fence_bytes
            status_after = operation('status')
            assert status_after['restart_fenced'] and status_after['managed_lease_available']
            def inventory():
                return {str(p.relative_to(spool)):hashlib.sha256(p.read_bytes()).hexdigest() for p in spool.rglob('*') if p.is_file()}
            source_before = inventory()
            assert source_before, 'Failing sink did not retain native WAL files'
            archive_path = folder/'managed-capture.tar'
            result = operation('capture',['--fence-nonce',observation['fence_nonce'],'--decoder',str(decoder),
                                          '--decoder-sha256',decoder_digest,'--output',str(archive_path)])
            assert inventory()==source_before and intent.read_bytes()==fence_bytes
            with tarfile.open(archive_path) as archive:
                manifest=json.load(archive.extractfile('manifest.json'))
                captured=[metric for batch in manifest['batch_files'] for metric in json.load(archive.extractfile(batch['archive_name']))['metrics']]
                assert archive.extractfile('configuration.toml').read()==config.read_bytes()
                assert Counter(helpers.metric_key(m) for m in captured)==Counter(helpers.metric_key(m) for m in before['metrics'])
                for item in manifest['source_files']:
                    assert hashlib.sha256(archive.extractfile(item['archive_name']).read()).hexdigest()==item['sha256']
            assert result==manifest and archive_path.stat().st_mode&0o777==0o600
            assert manifest['managed_fence']['capture_start']['fence_nonce']==observation['fence_nonce']
            assert manifest['managed_fence']['capture_end']['managed_lease_exclusive']
            assert manifest['source_quiescence']=='not_established' and manifest['live_queue_empty_status']=='unverified'
            blocked=subprocess.run(launch,capture_output=True,text=True,timeout=15)
            assert blocked.returncode==2 and 'collector_restart_fenced' in blocked.stderr
            assert inventory()==source_before
            return {'case':'orphaned_telegraf' if orphan else 'live_supervisor','supervisor_exit_code':process.returncode,
                    'running':record,'concurrent_launch_blocked':True,'fence':observation,'retry_nonce_preserved':True,
                    'status_before':status_before,'status_after':status_after,'capture':manifest,
                    'source_sha256_unchanged':source_before,'restart_blocked':True,'original_metrics_preserved':len(captured)}
        finally:
            if child_pidfd is not None:
                try:signal.pidfd_send_signal(child_pidfd,signal.SIGKILL)
                except ProcessLookupError:pass
                os.close(child_pidfd)
            if process is not None and process.poll() is None:
                process.kill();process.wait(timeout=8)


def main():
    parser=argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--telegraf',required=True,type=Path)
    parser.add_argument('--config',required=True,type=Path)
    parser.add_argument('--decoder',required=True,type=Path)
    parser.add_argument('--report',required=True,type=Path)
    args=parser.parse_args()
    approved=args.config.read_text()
    version=subprocess.run([str(args.telegraf),'version'],check=True,capture_output=True,text=True,timeout=10).stdout.strip()
    assert version.startswith('Telegraf 1.40.3 ')
    with tempfile.TemporaryDirectory(prefix='noc-managed-native-') as temporary:
        folder=Path(temporary)
        report={'recorded_at':datetime.now(timezone.utc).isoformat(),'telegraf_version':version,
                'telegraf_sha256':hashlib.sha256(args.telegraf.read_bytes()).hexdigest(),
                'decoder_sha256':hashlib.sha256(args.decoder.read_bytes()).hexdigest(),
                'scope':'Installed Telegraf with deterministic file input and failing exec sink; managed Linux processes only',
                'cases':[exercise(args.telegraf,approved,args.decoder,folder/name,orphan)
                         for name,orphan in [('supervised',False),('orphaned',True)]],
                'systemd_qualified':False,'real_device_http_store_qualified':False,
                'global_source_quiescence':'unverified','repair_release_authorization_implemented':False,'production_ready':False}
        fd=os.open(args.report,os.O_WRONLY|os.O_CREAT|os.O_EXCL|os.O_NOFOLLOW,0o600)
        with os.fdopen(fd,'w') as stream:
            json.dump(report,stream,indent=2);stream.write('\n');stream.flush();os.fsync(stream.fileno())
    print('Passed 2 installed Telegraf managed launch/fence/capture/restart controls; production qualification remains open.')


if __name__=='__main__':main()
