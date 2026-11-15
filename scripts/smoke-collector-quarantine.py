#!/usr/bin/env python3
"""Installed Telegraf quarantine-all exercise with test keys and API claim double.

Creates isolated file-input/failing-exec-sink spools. No live API/SQL/HTTPS,
systemd, devices, live API/store admission or production keys. Optional release
resumes the actual managed selected spool under a test-key/API-double claim.
"""
import argparse
from datetime import datetime, timedelta, timezone
import hashlib
import importlib.util
import json
import os
from pathlib import Path
import shutil
import subprocess
import tempfile
import time
import uuid
from unittest.mock import patch
from collections import Counter

from smoke_support import current_database_schema

ROOT = Path(__file__).resolve().parents[1]
def module(name, filename):
    spec = importlib.util.spec_from_file_location(name, ROOT / 'scripts' / filename)
    result = importlib.util.module_from_spec(spec); spec.loader.exec_module(result)
    return result
q = module('native_quarantine_smoke', 'collector-quarantine.py')
managed = module('native_quarantine_managed', 'smoke-collector-host.py')
release = module('native_release_smoke', 'collector-release.py')
backout = module('native_backout_smoke', 'collector-backout.py')

def exercise(args, temporary):
    folder = temporary / 'managed'
    original = managed.exercise(args.telegraf, args.config.read_text(), args.decoder, folder, False)
    config = folder / 'reviewed.conf'; archive = folder / 'managed-capture.tar'
    collector = original['running']['binding']['collector_id']; revision = original['running']['binding']['config_revision']
    control = folder / 'control'; binding = {'collector': collector, 'revision': revision, 'digest': q.hashed(config.read_bytes())}
    observation = next((control / collector).glob('fence-observation-*.json')).name
    binary_hash = q.hashed(args.telegraf.read_bytes())
    challenge = q.authority.create_challenge(config, binding, control, original['fence']['fence_nonce'], 'quarantine',
                                            args.telegraf, binary_hash, observation)
    archive_hash = q.hashed(archive.read_bytes()); packet = q.capture_packet(archive, archive_hash)
    if args.selected:
        packet['selection']['disposition'] = 'quarantine_selected'
        packet['selection']['records'][1]['disposition'] = 'replay'
    selection = folder / 'selection.json'; selection.write_bytes(q.encoded(packet['selection'])); selection.chmod(0o600)
    count = len(packet['selection']['records']); assert count == 2
    private = folder / 'test-private.pem'; public = folder / 'test-public.pem'
    subprocess.run(['openssl', 'genpkey', '-algorithm', 'ED25519', '-out', str(private)], check=True, capture_output=True)
    private.chmod(0o600)
    subprocess.run(['openssl', 'pkey', '-in', str(private), '-pubout', '-out', str(public)], check=True, capture_output=True)
    public.chmod(0o644)
    der = subprocess.run(['openssl', 'pkey', '-in', str(private), '-pubout', '-outform', 'DER'], check=True, capture_output=True).stdout
    assert der[:12] == bytes.fromhex('302a300506032b6570032100'); key_id = q.hashed(der[12:])
    now = datetime.now(timezone.utc); workspace, installation, proposer, approver = [str(uuid.uuid4()) for _ in range(4)]
    plan = {'format': 'collector-quarantine-plan-v1', 'archive_sha256': archive_hash,
            'manifest_sha256': packet['manifest_sha256'], 'configuration_sha256': binding['digest'],
            'local_fence_sha256': challenge['challenge']['fence_observation_sha256'],
            'selection_sha256': q.hashed(selection.read_bytes()), 'native_record_count': count,
            'quarantine_record_count': count - int(args.selected), 'replay_record_count': int(args.selected),
            'disposition': 'quarantine_selected' if args.selected else 'quarantine_all',
            'custody_reference': 'Isolated native test fixture; not an operational loss approval'}
    source_binding = {'workspace_id': workspace, 'collector_id': collector, 'site': 'Tripoli', 'asset_id': collector,
                      'source_asset_id': 'isolated-file-input', 'collector_definition_hash': revision,
                      'credential_generation': 0, 'credential_fingerprint': 'a' * 64, 'monitoring_profile_sha256': 'b' * 64}
    source = {'kind': 'noc.collector-repair-authority-source-v1', 'id': str(uuid.uuid4()), 'installation_id': installation,
              'database_schema': current_database_schema(), 'operation': 'quarantine', 'repair_id': original['fence']['repair_id'],
              'source_version': 5, 'repair_generation': 1, 'binding': source_binding,
              'binding_sha256': q.hashed(json.dumps(source_binding, separators=(',', ':')).encode()), 'plan_json': q.encoded(plan).decode(),
              'plan_sha256': q.hashed(q.encoded(plan)), 'challenge_json': challenge['challenge_json'],
              'challenge_sha256': challenge['challenge_sha256'], 'requested_by': proposer, 'proposer_id': proposer,
              'approver_id': approver, 'approved_at': (now - timedelta(seconds=10)).isoformat(),
              'approval_expires_at': (now + timedelta(minutes=30)).isoformat(), 'execution_sha256': '', 'executor_id': '',
              'released_by': '', 'released_at': '', 'captured_at': now.isoformat(), 'expires_at': challenge['challenge']['expires_at']}
    source_path = folder / 'test-source.json'; source_raw = q.encoded(source); source_path.write_bytes(source_raw); source_path.chmod(0o600)
    signed = folder / 'test-signed.json'
    result = subprocess.run([str(args.verifier), 'collector-repair-seal', '--input', str(source_path), '--expected-sha256', q.hashed(source_raw),
                             '--key', str(private), '--output', str(signed)], capture_output=True, text=True, timeout=12)
    assert result.returncode == 0, result.stderr
    signed_hash = q.hashed(signed.read_bytes()); session = folder / 'test-session.json'
    session.write_bytes(q.encoded({'session_cookie': 'A' * 64, 'csrf_token': 'B' * 64})); session.chmod(0o600)
    def api_double(origin, ca, session_file, supplied, raw, digest, nonce):
        assert supplied == source and digest == signed_hash
        t = datetime.now(timezone.utc)
        return {'format': 'collector-host-claim-v1', 'authority_id': source['id'], 'repair_id': source['repair_id'],
                'operation': 'quarantine', 'challenge_sha256': source['challenge_sha256'], 'signed_sha256': signed_hash,
                'claim_nonce': nonce, 'claimed_by': proposer, 'claimed_at': t.isoformat(), 'valid_until': (t + timedelta(seconds=30)).isoformat(),
                'source_version': 5, 'connector_version': 6, 'host_execution_status': 'not_observed', 'local_fence_release_status': 'not_performed'}
    fence_bytes = (control / collector / 'fence.json').read_bytes()
    executor_type = q.QuarantineSelected if args.selected else q.QuarantineAll
    with executor_type(archive, selection) as executor, patch.object(q.authority, 'api_claim', side_effect=api_double):
        report = q.authority.claim(config, binding, control, signed, signed_hash, args.verifier, q.hashed(args.verifier.read_bytes()),
            public, key_id, args.telegraf, binary_hash, observation, 'https://fixture.invalid', folder / 'unused-ca', session,
            workspace, installation, executor=executor)
    spool = folder / 'buffer' / collector / revision; retained = spool.with_name(report['retained_name'])
    assert (control / collector / 'fence.json').read_bytes() == fence_bytes
    if not args.selected: assert not list(spool.iterdir())
    actual = {str(p.relative_to(retained)): q.hashed(p.read_bytes()) for p in retained.rglob('*') if p.is_file()}
    assert actual == original['source_sha256_unchanged']
    inspected = q.inspect(config, binding, control, source['id'], archive, selection)
    assert inspected['outcome'] == 'quarantine_exchange_observed'
    launch = [str(Path(os.sys.executable)), str(ROOT / 'scripts/collector-host.py'), 'run', '--config', str(config),
              '--collector', collector, '--revision', revision, '--configuration-sha256', binding['digest'], '--control-root', str(control),
              '--binary', str(args.telegraf), '--binary-sha256', binary_hash]
    blocked = subprocess.run(launch, capture_output=True, text=True, timeout=15)
    assert blocked.returncode == 2 and 'collector_restart_fenced' in blocked.stderr
    replay_evidence = None
    if args.selected:
        # Replay only a separate disposable copy. The source remains under its
        # original managed fence, so this does not qualify local release.
        def files(path): return {str(p.relative_to(path)): q.hashed(p.read_bytes()) for p in path.rglob('*') if p.is_file()}
        rebuilt_before = files(spool)
        rebuilt, replay_count = q.selected_native(q.capture_packet(archive, archive_hash), selection.read_bytes(), 'quarantine_selected')
        assert replay_count == 1
        replay_raw = b''.join(raw for segments in rebuilt.values() for raw in segments.values())
        expected = q.export.decode(args.decoder, q.hashed(args.decoder.read_bytes()), replay_raw, revision)
        copied = folder / 'replay-copy' / collector / revision
        copied.parent.mkdir(mode=0o700, parents=True); shutil.copytree(spool, copied)
        replay_config = folder / 'copy-replay.conf'
        replay_config.write_text(config.read_text().replace(json.dumps(str(spool)), json.dumps(str(copied)))); replay_config.chmod(0o600)
        (folder / 'input.lp').write_text('')
        accepted = folder / 'selected-accepted.json'
        (folder / 'sink.py').write_text('''import json,os,sys
from pathlib import Path
value=json.loads(sys.stdin.read())
target=Path(sys.argv[1]).with_name('selected-accepted.json')
with target.open('w') as output:
    json.dump(value,output);output.flush();os.fsync(output.fileno())
''')
        replay_log = folder / 'copy-replay.log'
        with replay_log.open('w') as output:
            process = subprocess.Popen([str(args.telegraf), '--config', str(replay_config)], stdout=output, stderr=output,
                                       start_new_session=True, umask=0o077)
            try:
                def received():
                    if not accepted.exists(): return None
                    try: return json.loads(accepted.read_text())
                    except json.JSONDecodeError: return None
                observed = managed.helpers.wait_for(process, received, replay_log)
                assert Counter(managed.helpers.metric_key(m) for m in observed['metrics']) == Counter(managed.helpers.metric_key(m) for m in expected)
                assert len(observed['metrics']) == 1
            finally: managed.helpers.stop(process)
        assert files(spool) == rebuilt_before and (control / collector / 'fence.json').read_bytes() == fence_bytes
        replay_evidence = {'scope': 'Separate disposable copy and successful exec sink only; original managed fence never released',
                           'restored_metrics': len(observed['metrics']), 'exact_original_values_tags_clocks': True,
                           'rebuilt_source_sha256_unchanged': rebuilt_before, 'real_api_store_admission': False}
    release_evidence=None
    if args.release:
        # This is the ACTUAL managed rebuilt path, not the disposable copy.
        # The sink is an explicit fixture; changing it does not qualify a real
        # remote output, credential policy, or backend admission/recovery.
        actual_binding=q.host.configuration(config,**binding)[1]
        local=control/collector;quarantine_id=source['id']
        fresh=release.authority.create_challenge(config,binding,control,original['fence']['fence_nonce'],'release',
                                                args.telegraf,binary_hash,observation)
        now=datetime.now(timezone.utc);releaser=str(uuid.uuid4())
        source.update(id=str(uuid.uuid4()),operation='release',source_version=7,requested_by=releaser,
                      executor_id=proposer,released_by=releaser,released_at=now.isoformat(),captured_at=now.isoformat(),
                      execution_sha256=q.hashed((local/('quarantine-complete-'+quarantine_id+'.json')).read_bytes()),
                      challenge_json=fresh['challenge_json'],challenge_sha256=fresh['challenge_sha256'],
                      expires_at=fresh['challenge']['expires_at'])
        release_raw=q.encoded(source);release_source=folder/'test-release-source.json';release_source.write_bytes(release_raw);release_source.chmod(0o600)
        release_signed=folder/'test-release-signed.json'
        sealed=subprocess.run([str(args.verifier),'collector-repair-seal','--input',str(release_source),'--expected-sha256',q.hashed(release_raw),
                              '--key',str(private),'--output',str(release_signed)],capture_output=True,text=True,timeout=12)
        assert sealed.returncode==0,sealed.stderr
        release_sha=q.hashed(release_signed.read_bytes())
        def release_double(origin,ca,session_file,supplied,raw,digest,nonce):
            assert supplied==source and digest==release_sha
            t=datetime.now(timezone.utc)
            return {'format':'collector-host-claim-v1','authority_id':source['id'],'repair_id':source['repair_id'],
                    'operation':'release','challenge_sha256':source['challenge_sha256'],'signed_sha256':digest,
                    'claim_nonce':nonce,'claimed_by':releaser,'claimed_at':t.isoformat(),'valid_until':(t+timedelta(seconds=30)).isoformat(),
                    'source_version':7,'connector_version':8,'host_execution_status':'not_observed','local_fence_release_status':'not_performed'}
        with patch.object(release.authority,'api_claim',side_effect=release_double):
            released=release.authority.claim(config,binding,control,release_signed,release_sha,args.verifier,q.hashed(args.verifier.read_bytes()),
                public,key_id,args.telegraf,binary_hash,observation,'https://fixture.invalid',folder/'unused-ca',session,workspace,installation,
                executor=release.Release(quarantine_id,archive,selection))
        assert release.inspect(config,binding,control)['outcome']=='release_commit_observed'
        assert not q.host.status(config,binding,control)['restart_fenced']
        archived=local/('released-fence-'+original['fence']['fence_nonce']+'.json')
        assert archived.read_bytes()==fence_bytes
        accepted=folder/'managed-accepted.json'
        (folder/'sink.py').write_text('''import json,os,sys
from pathlib import Path
value=json.loads(sys.stdin.read())
target=Path(sys.argv[1]).with_name('managed-accepted.json')
with target.open('w') as output:
    json.dump(value,output);output.flush();os.fsync(output.fileno())
''')
        launch_log=folder/'released-managed.log'
        with launch_log.open('w') as output:
            process=subprocess.Popen(launch,stdout=output,stderr=output,start_new_session=True,umask=0o077)
            try:
                def received():
                    if not accepted.exists():return None
                    try:return json.loads(accepted.read_text())
                    except json.JSONDecodeError:return None
                observed=managed.helpers.wait_for(process,received,launch_log)
                assert Counter(managed.helpers.metric_key(m) for m in observed['metrics'])==Counter(managed.helpers.metric_key(m) for m in expected)
                assert len(observed['metrics'])==1
            finally:managed.helpers.stop(process)
        assert {str(p.relative_to(retained)):q.hashed(p.read_bytes()) for p in retained.rglob('*') if p.is_file()}==actual
        assert archived.read_bytes()==fence_bytes
        release_evidence={'scope':'Actual managed rebuilt spool, test signing key/API claim double and successful exec sink',
                          'local_release':released,'managed_configuration_binding':actual_binding,'managed_spool_resumed':True,
                          'restored_metrics':1,'exact_original_values_tags_clocks':True,'original_native_files_unchanged':True,
                          'real_api_store_admission':False,'service_recovery_status':'unverified','production_ready':False}
    backout_evidence=None
    if args.backout:
        abort=release.abort(config,binding,control,source['id'])
        assert abort['active_fence_verified'] and abort['prior_release_commit_observed'] is True
        current_before=files(spool);current_inode=q.host.inode(spool.stat());original_inode=q.host.inode(retained.stat())
        snapshot=folder/'actual-current-backout.json'
        backout_plan=backout.plan(config,binding,control,original['fence']['fence_nonce'],quarantine_id,archive,selection,
                                  snapshot,'Installed original-preserving backout fixture; no restart or duplicate-delivery clearance')
        fresh=backout.authority.create_challenge(config,binding,control,original['fence']['fence_nonce'],'backout',args.telegraf,binary_hash,observation)
        now=datetime.now(timezone.utc)
        source.update(id=str(uuid.uuid4()),operation='backout',source_version=10,repair_generation=2,requested_by=proposer,proposer_id=proposer,
                      approver_id=approver,approved_at=now.isoformat(),approval_expires_at=(now+timedelta(minutes=30)).isoformat(),
                      released_by='',released_at='',executor_id=proposer,execution_sha256=backout_plan['quarantine_report_sha256'],
                      plan_json=q.encoded(backout_plan).decode(),plan_sha256=q.hashed(q.encoded(backout_plan)),
                      challenge_json=fresh['challenge_json'],challenge_sha256=fresh['challenge_sha256'],
                      captured_at=now.isoformat(),expires_at=fresh['challenge']['expires_at'])
        raw=q.encoded(source);path=folder/'test-backout-source.json';path.write_bytes(raw);path.chmod(0o600)
        signed_path=folder/'test-backout-signed.json'
        sealed=subprocess.run([str(args.verifier),'collector-repair-seal','--input',str(path),'--expected-sha256',q.hashed(raw),
                               '--key',str(private),'--output',str(signed_path)],capture_output=True,text=True,timeout=12)
        assert sealed.returncode==0,sealed.stderr
        signed_sha=q.hashed(signed_path.read_bytes())
        def backout_double(origin,ca,session_file,supplied,raw,digest,nonce):
            assert supplied==source and digest==signed_sha
            t=datetime.now(timezone.utc)
            return {'format':'collector-host-claim-v1','authority_id':source['id'],'repair_id':source['repair_id'],'operation':'backout',
                    'challenge_sha256':source['challenge_sha256'],'signed_sha256':digest,'claim_nonce':nonce,'claimed_by':proposer,
                    'claimed_at':t.isoformat(),'valid_until':(t+timedelta(seconds=30)).isoformat(),'source_version':source['source_version'],'connector_version':source['source_version']+1,
                    'host_execution_status':'not_observed','local_fence_release_status':'not_performed'}
        retry_path=None;retry_result=None
        if args.backout_retry:
            def short_claim(*args):
                value=backout_double(*args);value['valid_until']=(datetime.now(timezone.utc)+timedelta(seconds=0.1)).isoformat();return value
            prior_id=source['id']
            with backout.Backout(archive,selection,snapshot) as executor,patch.object(backout.authority,'api_claim',side_effect=short_claim),patch.object(backout.q,'exchange',side_effect=OSError('explicit preexchange interruption')):
                try:
                    backout.authority.claim(config,binding,control,signed_path,signed_sha,args.verifier,q.hashed(args.verifier.read_bytes()),public,key_id,args.telegraf,binary_hash,observation,'https://fixture.invalid',folder/'unused-ca',session,workspace,installation,executor=executor)
                except (OSError,backout.Error):pass
                else:raise AssertionError('interruption did not retain the original layout')
            assert q.host.inode(spool.stat())==current_inode and q.host.inode(retained.stat())==original_inode
            prior_receipt=(control/collector/('authorization-claim-'+prior_id+'.json')).read_bytes()
            root_block=control/collector/('backout-fence-'+quarantine_id+'.json')
            prior_block=root_block.read_bytes() if root_block.exists() else None
            time.sleep(0.12)
            retry_path=folder/'backout-retry-evidence.json'
            proof=backout.retry_proof(config,binding,control,signed_path,snapshot,archive,selection,retry_path)
            t=datetime.now(timezone.utc)
            review={'format':'collector-backout-retry-review-v1','authority_id':prior_id,'repair_id':source['repair_id'],
                    'plan_sha256':source['plan_sha256'],'claim_nonce':proof['claim_nonce'],'prior_claim_sha256':proof['prior_claim_sha256'],
                    'signed_sha256':signed_sha,'evidence_json':retry_path.read_text(),'evidence_sha256':q.hashed(retry_path.read_bytes()),
                    'reviewed_by':approver,'reviewed_at':t.isoformat(),'reviewed_connector_version':12,
                    'verification_status':'operator_report_only','decision_authority':'fresh_backout_capture_only'}
            fresh=backout.authority.create_challenge(config,binding,control,original['fence']['fence_nonce'],'backout',args.telegraf,binary_hash,observation)
            source.update(id=str(uuid.uuid4()),source_version=13,backout_retry=review,challenge_json=fresh['challenge_json'],
                          challenge_sha256=fresh['challenge_sha256'],captured_at=datetime.now(timezone.utc).isoformat(),expires_at=fresh['challenge']['expires_at'])
            raw=q.encoded(source);path=folder/'test-backout-retry-source.json';path.write_bytes(raw);path.chmod(0o600)
            signed_path=folder/'test-backout-retry-signed.json'
            sealed=subprocess.run([str(args.verifier),'collector-repair-seal','--input',str(path),'--expected-sha256',q.hashed(raw),'--key',str(private),'--output',str(signed_path)],capture_output=True,text=True,timeout=12)
            assert sealed.returncode==0,sealed.stderr
            signed_sha=q.hashed(signed_path.read_bytes())
            retry_result={'scope':'Real native layout/CLI with explicit preexchange fault, test review and API claim double',
                          'prior_authority_id':prior_id,'replacement_authority_id':source['id'],'local_evidence':proof,'review':review,
                          'prior_receipt_sha256':q.hashed(prior_receipt),'prior_permanent_block_sha256':q.hashed(prior_block) if prior_block is not None else None}
        with backout.Backout(archive,selection,snapshot,retry_path) as executor,patch.object(backout.authority,'api_claim',side_effect=backout_double):
            backed=backout.authority.claim(config,binding,control,signed_path,signed_sha,args.verifier,q.hashed(args.verifier.read_bytes()),
                public,key_id,args.telegraf,binary_hash,observation,'https://fixture.invalid',folder/'unused-ca',session,workspace,installation,executor=executor)
        assert q.host.inode(spool.stat())==original_inode and q.host.inode(retained.stat())==current_inode
        if retry_result is not None:
            assert (control/collector/('authorization-claim-'+prior_id+'.json')).read_bytes()==prior_receipt
            if prior_block is not None:assert root_block.read_bytes()==prior_block
            retry_result['prior_receipt_unchanged']=True;retry_result['prior_permanent_block_unchanged']=prior_block is not None
        assert files(spool)==actual and files(retained)==current_before
        inspected_backout=backout.inspect(config,binding,control,source['id'],archive,selection)
        assert inspected_backout['outcome']=='backout_commit_observed'
        blocked=subprocess.run(launch,capture_output=True,text=True,timeout=15)
        assert blocked.returncode==2 and 'collector_restart_fenced' in blocked.stderr
        backout_evidence={'scope':'Actual native original/current spools AFTER managed selected replay, test keys/API claim double',
                          'report':backed,'inspection':inspected_backout,'full_original_native_files_restored':True,
                          'actual_postreplay_current_files_preserved':True,'both_directory_inodes_preserved':True,
                          'managed_restart_blocked':True,'duplicate_delivery_status':'unverified','production_ready':False,'reviewed_retry':retry_result}
    return {'scope': 'Installed Telegraf file-input/failing-exec sink, real decoder/CLI/Linux exchange, test signing key and explicit API claim double',
            'native_record_count': count, 'native_source_sha256_preserved': actual, 'configuration_sha256': binding['digest'],
            'archive_sha256': archive_hash, 'manifest_sha256': packet['manifest_sha256'], 'selection_sha256': q.hashed(selection.read_bytes()),
            'claim_api_transport': 'double_not_live_authority', 'test_key_id': key_id, 'completion': report, 'inspection': inspected,
            'restart_blocked': not args.release or args.backout, 'original_clocks_and_metrics_verified_by_managed_capture': True,
            'local_fence_unchanged':not args.release,'original_fence_bytes_preserved':True,
            'native_copy_replay': replay_evidence,'native_managed_release':release_evidence,'native_backout':backout_evidence,
            'real_device_http_store_qualified': False, 'systemd_qualified': False, 'production_ready': False}

def main():
    parser = argparse.ArgumentParser(description=__doc__)
    for name in ('telegraf', 'config', 'decoder', 'verifier', 'report'): parser.add_argument('--' + name, type=Path, required=True)
    parser.add_argument('--selected', action='store_true', help='Stage one native record and replay only a separate disposable copy')
    parser.add_argument('--release',action='store_true',help='With --selected, release and resume the actual managed rebuilt spool under test authority')
    parser.add_argument('--backout',action='store_true',help='After managed selected replay, restore originals and retain actual current data under a fresh test backout claim')
    parser.add_argument('--backout-retry',action='store_true',help='Interrupt native backout before exchange, preserve the expired claim and retry with reviewed fresh authority')
    args = parser.parse_args(); os.umask(0o077)
    if args.release and not args.selected:parser.error('--release requires --selected')
    if args.backout and not args.release:parser.error('--backout requires --release')
    if args.backout_retry and not args.backout:parser.error('--backout-retry requires --backout')
    version = subprocess.run([str(args.telegraf), 'version'], capture_output=True, text=True, check=True, timeout=10).stdout.strip()
    assert version.startswith('Telegraf 1.40.3 ')
    with tempfile.TemporaryDirectory(prefix='noc-native-quarantine-') as temporary:
        report = {'recorded_at': datetime.now(timezone.utc).isoformat(), 'telegraf_version': version,
                  'telegraf_sha256': q.hashed(args.telegraf.read_bytes()), 'decoder_sha256': q.hashed(args.decoder.read_bytes()),
                  'verifier_sha256': q.hashed(args.verifier.read_bytes()), 'cases': [exercise(args, Path(temporary))], 'production_ready': False}
    fd = os.open(args.report, os.O_WRONLY | os.O_CREAT | os.O_EXCL | os.O_NOFOLLOW, 0o600)
    with os.fdopen(fd, 'w') as stream: json.dump(report, stream, indent=2); stream.write('\n'); stream.flush(); os.fsync(stream.fileno())
    print('Passed installed Telegraf '+('selected rebuilding and managed release/replay' if args.release else
          'selected rebuilding and isolated-copy replay' if args.selected else 'quarantine-all empty replacement')
          + (' and reviewed backout retry' if args.backout_retry else ' and original-preserving backout' if args.backout else '')
          + '; actual API/HTTPS/SQL, service recovery and production acceptance remain unqualified.')

if __name__ == '__main__': main()
