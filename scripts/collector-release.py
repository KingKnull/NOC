#!/usr/bin/env python3
"""Release a verified repaired managed collector under a fresh signed claim.

The active fence is archived only after exact originals/replacement and durable
release lineage are verified. Abort restores blocking state, never spool data.
"""
import argparse
import ctypes
from datetime import datetime, timezone
import importlib.util
import json
import os
from pathlib import Path
import subprocess
import sys
import time

spec=importlib.util.spec_from_file_location('release_quarantine',Path(__file__).with_name('collector-quarantine.py'))
q=importlib.util.module_from_spec(spec);spec.loader.exec_module(q)
authority=q.authority;host=q.host;Error=host.Error

def move(directory,source,target):
    function=getattr(ctypes.CDLL(None,use_errno=True),'renameat2',None)
    if function is None:raise Error('linux_no_replace_rename_required')
    function.argtypes=[ctypes.c_int,ctypes.c_char_p,ctypes.c_int,ctypes.c_char_p,ctypes.c_uint]
    function.restype=ctypes.c_int
    if function(directory,source.encode('ascii'),directory,target.encode('ascii'),1):
        code=ctypes.get_errno();raise OSError(code,os.strerror(code))

def raw_publish(directory,name,raw):
    if len(raw)>65536:raise Error('retained_authorization_byte_budget')
    fd=os.open(name,os.O_WRONLY|os.O_CREAT|os.O_EXCL|os.O_NOFOLLOW,0o600,dir_fd=directory)
    with os.fdopen(fd,'wb') as stream:stream.write(raw);stream.flush();os.fsync(stream.fileno())
    os.fsync(directory)

def locks(control,lease):
    host.Control.check(control)
    host.exclusive_held(control.coordination_fd,control.registry['locks']['coordination.lock'])
    host.exclusive_held(lease,control.registry['locks']['lease.lock'])

class Release:
    def __init__(self,identifier,archive,selection):
        self.identifier=identifier;self.archive=archive;self.selection=selection
    def prepare(self,guard,source,intent):
        if source['operation']!='release':raise Error('independent_release_authority_required')
        if not host.canonical_uuid(self.identifier):raise Error('invalid_quarantine_authority_id')
        if host.read_json(guard.control.directory,'backout-fence-'+self.identifier+'.json') is not None:
            raise Error('quarantine_superseded_by_backout_independent_reconciliation_required')
        observed=q.inspect_locked(guard,self.identifier,self.archive,self.selection)
        if observed['outcome']!='quarantine_exchange_observed':raise Error('completed_quarantine_exchange_required')
        directory=guard.control.directory
        report_raw=host.read_at(directory,'quarantine-complete-'+self.identifier+'.json')
        report=authority.parse(report_raw);journal=q.journal_at(directory,self.identifier)
        journal_raw=host.read_at(directory,'quarantine-intent-'+self.identifier+'.json')
        if (q.hashed(report_raw)!=source['execution_sha256'] or report.get('journal_sha256')!=q.hashed(journal_raw)
                or report.get('plan_sha256')!=source['plan_sha256'] or journal['plan_sha256']!=source['plan_sha256']
                or report.get('repair_id')!=source['repair_id'] or report.get('authority_id')!=self.identifier
                or report.get('original_inode')!=journal['original_inode'] or report.get('replacement_inode')!=journal['replacement_inode']
                or report.get('host_execution_status') not in ('quarantine_all_committed','quarantine_selected_committed')
                or report.get('local_fence_release_status')!='not_performed' or report.get('managed_restart_fenced') is not True):
            raise Error('exact_local_execution_report_required')
        plan=authority.parse(source['plan_json'])
        if any(plan[k]!=journal[k] for k in ('archive_sha256','manifest_sha256','selection_sha256')):
            raise Error('release_original_plan_changed')
        previous=host.read_json(directory,'release-intent.json')
        if previous is not None:
            # A prior completed episode may be retained when the next fence is
            # active. An unresolved same-fence attempt cannot be overwritten.
            record=guard.control.release_record()
            if record[0]['fence_nonce']==guard.nonce:raise Error('local_release_already_pending_abort_and_review')
            previous_nonce=record[0]['fence_nonce'];name='released-fence-'+previous_nonce+'.json'
            if q.hashed(host.read_at(directory,name))!=record[0]['fence_sha256']:raise Error('prior_release_history_changed')
        self.journal=journal;self.journal_sha=q.hashed(journal_raw);self.report_sha=q.hashed(report_raw)
        self.previous=previous
        guard.evidence({k:v for k,v in guard.actual.items() if k!='buffer_mode'})
    def execute(self,guard,source,claim):
        directory=guard.control.directory
        def tick():
            if time.monotonic()>=guard.claim_monotonic_deadline or datetime.now(timezone.utc)>=authority.utc(claim['valid_until']):
                raise Error('release_claim_expired_preserve_blocking_state')
            guard.evidence({k:v for k,v in guard.actual.items() if k!='buffer_mode'})
        tick()
        q.inspect_locked(guard,self.identifier,self.archive,self.selection)
        if self.previous is not None:
            move(directory,'release-intent.json','release-intent-'+self.previous['authority_id']+'.json');os.fsync(directory)
        protocol=host.read_json(directory,'release-protocol.json')
        if protocol is None:
            host.publish(directory,'release-protocol.json',{'format':'collector-release-protocol-v1','collector_id':guard.actual['collector_id'],'locks':guard.control.registry['locks']})
        signed_name='release-authorization-'+source['id']+'.json'
        raw_publish(directory,signed_name,guard.authority_envelope)
        tick()
        ready={'format':'collector-local-release-ready-v1','authority_id':source['id'],'repair_id':source['repair_id'],
               'fence_nonce':guard.nonce,'binding':guard.actual,'locks':guard.control.registry['locks'],
               'fence_sha256':q.hashed(host.read_at(directory,'fence.json')),'fence_inode':list(guard.fence_identity[:2]),
               'source':source,'claim':claim,'issued_at':host.stamp(),'quarantine_authority_id':self.identifier,
               'quarantine_report_sha256':self.report_sha,'quarantine_journal_sha256':self.journal_sha,
               'signed_sha256':guard.authority_envelope_sha256}
        ready_name='release-ready-'+source['id']+'.json';host.publish(directory,ready_name,ready)
        intent={'format':'collector-local-release-intent-v1','authority_id':source['id'],'repair_id':source['repair_id'],
                'fence_nonce':guard.nonce,'binding':guard.actual,'locks':guard.control.registry['locks'],
                'fence_sha256':ready['fence_sha256'],'fence_inode':ready['fence_inode'],'ready_name':ready_name,
                'ready_sha256':q.hashed(host.read_at(directory,ready_name)),
                'ready_inode':host.inode(os.stat(ready_name,dir_fd=directory,follow_symlinks=False)),
                'signed_name':signed_name,'signed_sha256':ready['signed_sha256'],
                'signed_inode':host.inode(os.stat(signed_name,dir_fd=directory,follow_symlinks=False))}
        host.publish(directory,'release-intent.json',intent)
        guard.control.release_record();tick()
        q.inspect_locked(guard,self.identifier,self.archive,self.selection);tick()
        # Durable authority/repair lineage precedes the one observable commit.
        # The original fence inode/bytes are retained; no unlink or overwrite.
        move(directory,'fence.json','released-fence-'+guard.nonce+'.json')
        os.fsync(directory)
        # A stalled rename/fsync can finish after the claim deadline. The move
        # may already be committed: never label that as a precommit failure.
        if time.monotonic()>=guard.claim_monotonic_deadline or datetime.now(timezone.utc)>=authority.utc(claim['valid_until']):
            raise Error('release_commit_observed_deadline_uncertain_inspect_before_abort_or_review')
        locks(guard.control,guard.lease)
        if host.configuration(guard.config,**guard.expected)[1]!=guard.actual:raise Error('release_configuration_changed_after_commit')
        if not guard.control.restart_allowed(guard.actual):raise Error('release_commit_not_verified')
        result={'format':'collector-local-release-observation-v1','authority_id':source['id'],'repair_id':source['repair_id'],
                'observed_at':host.stamp(),'local_fence_release_status':'released','collector_started':False,
                'local_release_commit_observed':True,'commit_durability_status':'directory_fsync_completed',
                'deadline_status':'commit_and_sync_observed_before_expiry',
                'spool_data_changed':False,'originals_preserved':True,'global_source_quiescence':'unverified',
                'service_recovery_status':'unverified','production_ready':False}
        host.publish(directory,'release-observed-'+source['id']+'.json',result)
        return result

def abort(config,binding,root,identifier):
    if not host.canonical_uuid(identifier):raise Error('invalid_release_authority_id')
    raw,actual=host.configuration(config,**binding);host.control_location(raw,root)
    with host.Control(root,actual['collector_id'],create=False) as control:
        with control.coordinated():
            lease=control.lease()
            try:
                locks(control,lease)
                receipt=host.read_json(control.directory,'authorization-claim-'+identifier+'.json')
                if (receipt is None or receipt.get('configuration_binding')!=actual or receipt.get('claim',{}).get('authority_id')!=identifier
                        or receipt['claim'].get('operation')!='release' or not host.canonical_uuid(receipt.get('fence_nonce'))):
                    raise Error('bound_release_claim_receipt_required')
                nonce=receipt['fence_nonce'];fence=host.read_json(control.directory,'fence.json')
                previous=host.read_json(control.directory,'release-abort-'+identifier+'.json')
                if previous is not None:
                    if (fence is None or previous.get('configuration_binding')!=actual or previous.get('fence_nonce')!=nonce
                            or previous.get('fence_sha256')!=q.hashed(host.read_at(control.directory,'fence.json'))
                            or previous.get('fence_inode')!=host.inode(os.stat('fence.json',dir_fd=control.directory,follow_symlinks=False))):
                        raise Error('abort_observation_no_longer_current')
                    return previous
                current=host.read_json(control.directory,'release-intent.json')
                record=control.release_record() if current is not None else None
                if record is not None and record[0]['authority_id']!=identifier:raise Error('different_release_intent_preserved')
                restored=False
                if fence is None:
                    if record is None or record[0]['authority_id']!=identifier:raise Error('current_release_intent_required')
                    name='released-fence-'+nonce+'.json';fence=host.read_json(control.directory,name)
                    host.validate_fence(fence,control.registry['locks'])
                    if fence['nonce']!=nonce or fence['binding']!=actual:raise Error('retained_fence_binding_changed')
                    if (q.hashed(host.read_at(control.directory,name))!=record[0]['fence_sha256']
                            or host.inode(os.stat(name,dir_fd=control.directory,follow_symlinks=False))!=record[0]['fence_inode']):
                        raise Error('retained_fence_identity_changed')
                    # Restoring a restart block grants no release/replay power.
                    move(control.directory,name,'fence.json');os.fsync(control.directory);restored=True
                host.validate_fence(fence,control.registry['locks'])
                if fence['nonce']!=nonce or fence['binding']!=actual:raise Error('active_fence_binding_changed')
                if record is not None and (q.hashed(host.read_at(control.directory,'fence.json'))!=record[0]['fence_sha256']
                        or host.inode(os.stat('fence.json',dir_fd=control.directory,follow_symlinks=False))!=record[0]['fence_inode']):
                    raise Error('active_fence_identity_changed')
                if current is not None:
                    if current.get('authority_id')!=identifier:raise Error('different_release_intent_preserved')
                    move(control.directory,'release-intent.json','release-aborted-intent-'+identifier+'.json');os.fsync(control.directory)
                observation=host.read_json(control.directory,'release-observed-'+identifier+'.json')
                commit_observed=restored or (observation is not None and observation.get('authority_id')==identifier
                    and observation.get('local_release_commit_observed') is True)
                result={'format':'collector-local-release-abort-v1','authority_id':identifier,'claim_nonce':receipt['claim']['claim_nonce'],
                        'repair_id':fence['repair_id'],'fence_nonce':nonce,'observed_at':host.stamp(),'configuration_binding':actual,
                        'fence_sha256':q.hashed(host.read_at(control.directory,'fence.json')),'active_fence_verified':True,
                        'fence_inode':host.inode(os.stat('fence.json',dir_fd=control.directory,follow_symlinks=False)),
                        'fence_restored':restored,'local_release_currently_committed':False,
                        'prior_release_commit_observed':True if commit_observed else None,
                        'prior_release_commit_status':'observed' if commit_observed else 'unverified','spool_data_changed':False,
                        'decision_authority':'restore_restart_block_only','service_recovery_status':'unverified','production_ready':False}
                host.publish(control.directory,'release-abort-'+identifier+'.json',result);return result
            finally:os.close(lease)

def inspect(config,binding,root):
    raw,actual=host.configuration(config,**binding);host.control_location(raw,root)
    with host.Control(root,actual['collector_id'],create=False) as control:
        with control.coordinated():
            lease=control.lease()
            try:
                locks(control,lease)
                if host.read_json(control.directory,'fence.json') is not None:
                    outcome='active_fence_retained'
                else:
                    if control.release_record() is None or not control.restart_allowed(actual):raise Error('release_commit_not_established')
                    outcome='release_commit_observed'
                return {'format':'collector-local-release-inspection-v1','outcome':outcome,'observed_at':host.stamp(),
                        'mutation_performed':False,'claim_resumed':False,'service_recovery_status':'unverified','production_ready':False}
            finally:os.close(lease)

def main(argv=None):
    parser=argparse.ArgumentParser(description=__doc__);parser.add_argument('operation',choices=['release','inspect','abort'])
    for name in ('config','control-root','archive','selection','authorization','verifier','public-key','binary','ca','session-file'):
        parser.add_argument('--'+name,type=Path)
    for name in ('collector','revision','configuration-sha256','quarantine-authority-id','authority-id','authorization-sha256',
                 'verifier-sha256','key-id','binary-sha256','fence-observation','api-origin','workspace','installation'):
        parser.add_argument('--'+name)
    args=parser.parse_args(argv)
    def require(*names):
        if any(getattr(args,k.replace('-','_')) is None for k in names):raise Error('required_release_arguments_missing')
    try:
        require('config','control-root','collector','revision','configuration-sha256')
        binding={'collector':args.collector,'revision':args.revision,'digest':args.configuration_sha256}
        if args.operation=='abort':
            require('authority-id');result=abort(args.config,binding,args.control_root,args.authority_id)
        elif args.operation=='inspect':result=inspect(args.config,binding,args.control_root)
        else:
            require('quarantine-authority-id','archive','selection','authorization','authorization-sha256','verifier','verifier-sha256',
                    'public-key','key-id','binary','binary-sha256','fence-observation','api-origin','ca','session-file','workspace','installation')
            result=authority.claim(args.config,binding,args.control_root,args.authorization,args.authorization_sha256,args.verifier,args.verifier_sha256,
                args.public_key,args.key_id,args.binary,args.binary_sha256,args.fence_observation,args.api_origin,args.ca,args.session_file,args.workspace,
                args.installation,executor=Release(args.quarantine_authority_id,args.archive,args.selection))
        print(json.dumps(result,sort_keys=True));return 0
    except Error as error:
        print('Collector release incomplete: '+str(error)+'. Preserve the original spool, control records and active/archived fence; inspect commit state.',file=sys.stderr);return 2
    except (OSError,ValueError,TypeError,KeyError,AttributeError,subprocess.SubprocessError):
        print('Collector release incomplete. Preserve originals, claim/intent and active/archived fence; inspect before another attempt.',file=sys.stderr);return 2

if __name__=='__main__':sys.exit(main())
