#!/usr/bin/env python3
"""Restore exact preserved originals under separate current backout authority.

The actual current spool (including private regular recovery artifacts) stays
preserved through one atomic exchange. Admission/restart remain fenced.
"""
import argparse
import base64
from datetime import datetime,timezone
import importlib.util
import json
import os
from pathlib import Path
import re
import subprocess
import sys
import time

spec=importlib.util.spec_from_file_location('backout_release',Path(__file__).with_name('collector-release.py'))
r=importlib.util.module_from_spec(spec);spec.loader.exec_module(r)
q=r.q;host=q.host;authority=q.authority;Error=host.Error
NAME=re.compile(r'[A-Za-z0-9_][A-Za-z0-9_.-]{0,199}')

def validate_plan(p):
    hashes={'quarantine_plan_sha256','quarantine_journal_sha256','quarantine_report_sha256','archive_sha256','manifest_sha256',
            'selection_sha256','configuration_sha256','fence_sha256','original_native_sha256','current_tree_sha256','current_snapshot_sha256'}
    fields=hashes|{'format','quarantine_authority_id','repair_id','fence_nonce','original_inode','current_inode','restore_action','duplicate_delivery_status','custody_reference'}
    if (not isinstance(p,dict) or set(p)!=fields or p.get('format')!='collector-backout-plan-v1'
            or any(not isinstance(p[k],str) or not host.SHA.fullmatch(p[k]) for k in hashes)
            or any(not host.canonical_uuid(p[k]) for k in ('quarantine_authority_id','repair_id','fence_nonce'))
            or any(not isinstance(p[k],list) or len(p[k])!=2 or any(type(v) is not int or v<0 for v in p[k]) or p[k][1]==0 for k in ('original_inode','current_inode'))
            or p['original_inode']==p['current_inode'] or p['original_inode'][0]!=p['current_inode'][0]
            or p['restore_action']!='restore_original_keep_fenced' or p['duplicate_delivery_status']!='unverified'
            or not isinstance(p['custody_reference'],str) or not 0<len(p['custody_reference'].strip())<=512):
        raise Error('invalid_exact_backout_plan')
    return p

def current_tree(path):
    """Bounded raw preservation inventory; no gob decode or replay inference."""
    fd=host.capacity.open_directory(path);native={};directories=[];files=[];total=0;count=0;started=time.monotonic()
    try:
        root_info=os.fstat(fd)
        if not host.private(root_info,True):raise Error('private_current_spool_required')
        outputs=q.inventory(fd)
        for name in sorted(outputs):
            if not NAME.fullmatch(name):raise Error('unsupported_current_output_name')
            child=os.open(name,os.O_RDONLY|os.O_DIRECTORY|os.O_NOFOLLOW,dir_fd=fd)
            try:
                info=os.fstat(child)
                if not host.private(info,True) or info.st_dev!=root_info.st_dev:raise Error('unsafe_current_output')
                entries=q.inventory(child);native[name]={};directories.append({'path':name,'inode':host.inode(info)})
                for filename in sorted(entries):
                    count+=1
                    if count>q.export.MAX_FILES or time.monotonic()-started>60 or not NAME.fullmatch(filename):raise Error('current_tree_work_budget_or_name')
                    item=os.stat(filename,dir_fd=child,follow_symlinks=False)
                    if not host.private(item) or item.st_dev!=root_info.st_dev:raise Error('unsafe_current_spool_file')
                    raw=q.export.read_file(child,filename,entries[filename],q.export.MAX_BYTES-total);total+=len(raw)
                    native[name][filename]=raw
                    files.append({'path':name+'/'+filename,'inode':host.inode(item),'bytes':len(raw),'sha256':q.hashed(raw)})
            finally:os.close(child)
    finally:os.close(fd)
    tree=q.Tree(path,native)
    try:
        if tree.original!=host.inode(root_info):raise Error('current_spool_replaced_during_snapshot')
        for item in directories:
            if host.inode(os.fstat(tree.outputs[item['path']][0]))!=item['inode']:raise Error('current_output_replaced_during_snapshot')
        for item in files:
            output,filename=item['path'].split('/',1)
            if host.inode(os.stat(filename,dir_fd=tree.outputs[output][0],follow_symlinks=False))!=item['inode']:raise Error('current_file_replaced_during_snapshot')
        tree.check(path.name)
    finally:tree.close()
    return {'format':'collector-backout-current-tree-v1','root_inode':host.inode(root_info),'directories':directories,
            'files':files,'total_bytes':total,'tree_sha256':q.native_digest(native)},native

def original_evidence(guard,identifier,archive,selection):
    journal=q.journal_at(guard.control.directory,identifier)
    journal_raw=host.read_at(guard.control.directory,'quarantine-intent-'+identifier+'.json')
    report_raw=host.read_at(guard.control.directory,'quarantine-complete-'+identifier+'.json');report=authority.parse(report_raw)
    if (journal['repair_id']!=guard.fence['repair_id'] or journal['configuration_binding']!=guard.actual
            or journal['locks']!=guard.control.registry['locks'] or journal['fence_nonce']!=guard.nonce
            or journal['fence_sha256']!=q.hashed(host.read_at(guard.control.directory,'fence.json'))
            or report.get('authority_id')!=identifier or report.get('repair_id')!=journal['repair_id']
            or report.get('plan_sha256')!=journal['plan_sha256'] or report.get('journal_sha256')!=q.hashed(journal_raw)
            or report.get('original_inode')!=journal['original_inode'] or report.get('replacement_inode')!=journal['replacement_inode']
            or report.get('host_execution_status') not in ('quarantine_all_committed','quarantine_selected_committed')
            or report.get('local_fence_release_status')!='not_performed' or report.get('managed_restart_fenced') is not True):
        raise Error('exact_completed_quarantine_lineage_required')
    packet=q.capture_packet(archive,journal['archive_sha256'])
    selected=authority.external(selection,q.MAX_SELECTION,secret=True)
    if q.hashed(selected)!=journal['selection_sha256'] or packet['manifest_sha256']!=journal['manifest_sha256']:
        raise Error('original_archive_selection_changed')
    q.selected_native(packet,selected,'quarantine_selected' if journal['format'].endswith('v2') else 'quarantine_all')
    if packet['configuration']!=host.configuration(guard.config,**guard.expected)[0]:raise Error('original_config_changed')
    _,spool,_=host.capacity.configuration(guard.config,{k:v for k,v in guard.actual.items() if k!='buffer_mode'})
    return journal,journal_raw,report_raw,packet,spool

def artifact_destination(path,spool,root):
    if not path.is_absolute() or '..' in path.parts:raise Error('absolute_artifact_path_required')
    # The plan/snapshot are read-only artifacts, never members of either
    # original/current native tree or the managed control namespace.
    if path.is_relative_to(spool.parent) or path.is_relative_to(root):raise Error('artifact_output_inside_managed_state')
    parent=host.capacity.open_directory(path.parent)
    try:
        try:os.stat(path.name,dir_fd=parent,follow_symlinks=False)
        except FileNotFoundError:return
        raise Error('artifact_output_already_exists')
    finally:os.close(parent)

def plan(config,binding,root,nonce,identifier,archive,selection,snapshot_output,custody):
    with host.CaptureGuard(config,binding,root,nonce) as guard:
        journal,journal_raw,report_raw,packet,spool=original_evidence(guard,identifier,archive,selection)
        artifact_destination(snapshot_output,spool,root)
        if host.read_json(guard.control.directory,'release-intent.json') is not None:raise Error('abort_pending_release_before_backout')
        if host.inode(spool.stat())!=journal['replacement_inode']:raise Error('current_quarantine_replacement_required')
        original=q.Tree(spool.with_name(journal['retained_name']),packet['native'])
        try:
            if original.original!=journal['original_inode']:raise Error('retained_original_inode_changed')
            original.check(journal['retained_name'])
            snapshot,_=current_tree(spool);snapshot_raw=q.encoded(snapshot)
            write_new(snapshot_output,snapshot_raw)
            guard.evidence({k:v for k,v in guard.actual.items() if k!='buffer_mode'})
            return {'format':'collector-backout-plan-v1','quarantine_authority_id':identifier,'repair_id':journal['repair_id'],
                    'quarantine_plan_sha256':journal['plan_sha256'],'quarantine_journal_sha256':q.hashed(journal_raw),
                    'quarantine_report_sha256':q.hashed(report_raw),'archive_sha256':journal['archive_sha256'],
                    'manifest_sha256':journal['manifest_sha256'],'selection_sha256':journal['selection_sha256'],
                    'configuration_sha256':guard.actual['configuration_sha256'],'fence_nonce':guard.nonce,
                    'fence_sha256':journal['fence_sha256'],'original_inode':journal['original_inode'],
                    'current_inode':snapshot['root_inode'],'original_native_sha256':q.native_digest(packet['native']),
                    'current_tree_sha256':snapshot['tree_sha256'],'current_snapshot_sha256':q.hashed(snapshot_raw),
                    'restore_action':'restore_original_keep_fenced','duplicate_delivery_status':'unverified','custody_reference':custody}
        finally:original.close()

def write_new(path,raw):
    directory=host.capacity.open_directory(path.parent)
    try:
        fd=os.open(path.name,os.O_WRONLY|os.O_CREAT|os.O_EXCL|os.O_NOFOLLOW,0o600,dir_fd=directory)
        with os.fdopen(fd,'wb') as stream:stream.write(raw);stream.flush();os.fsync(stream.fileno())
        os.fsync(directory)
    finally:os.close(directory)

def retry_evidence_locked(guard,signed_raw,snapshot_raw,archive,selection,observed_at):
    """Check CURRENT layout even if prior execution died before intent writing.

    The receipt pins the previously verified envelope. Historical bytes do
    not grant authority; the next execution still verifies a fresh signature.
    """
    envelope=authority.parse(signed_raw);payload=base64.b64decode(envelope['payload_base64'],validate=True)
    source=authority.parse(payload);p=validate_plan(authority.parse(source['plan_json']))
    if not host.canonical_uuid(source.get('id')):raise Error('invalid_prior_backout_authority_id')
    receipt=host.read_json(guard.control.directory,'authorization-claim-'+source['id']+'.json')
    if receipt is None:raise Error('consumed_backout_claim_required')
    claim=receipt.get('claim',{})
    expected={'format':'collector-host-claim-v1','authority_id':source['id'],'repair_id':source['repair_id'],'operation':'backout',
              'challenge_sha256':source['challenge_sha256'],'signed_sha256':q.hashed(signed_raw),'claimed_by':source['requested_by'],
              'source_version':source['source_version'],'connector_version':source['source_version']+1,
              'host_execution_status':'not_observed','local_fence_release_status':'not_performed'}
    if (source['operation']!='backout' or q.hashed(payload)!=envelope['payload_sha256']
            or q.hashed(source['plan_json'].encode())!=source['plan_sha256']
            or any(claim.get(k)!=v for k,v in expected.items())
            or set(claim)!=set(expected)|{'claim_nonce','claimed_at','valid_until'}
            or type(claim.get('source_version')) is not int or type(claim.get('connector_version')) is not int
            or not host.canonical_uuid(claim.get('claim_nonce')) or receipt.get('configuration_binding')!=guard.actual
            or receipt.get('fence_nonce')!=guard.nonce or source['repair_id']!=guard.fence['repair_id']
            or source['binding']['collector_id']!=guard.actual['collector_id']
            or source['binding']['collector_definition_hash']!=guard.actual['config_revision']
            or not authority.utc(source['captured_at'])<=authority.utc(claim['claimed_at'])<authority.utc(claim['valid_until'])<=authority.utc(source['expires_at'])
            or (authority.utc(claim['valid_until'])-authority.utc(claim['claimed_at'])).total_seconds()>30
            or authority.utc(observed_at)<authority.utc(claim['valid_until'])):
        raise Error('exact_expired_backout_claim_required')
    journal,journal_raw,report_raw,packet,spool=original_evidence(guard,p['quarantine_authority_id'],archive,selection)
    root_backout_block(guard,p['quarantine_authority_id'])
    if host.read_json(guard.control.directory,'release-intent.json') is not None:raise Error('abort_pending_release_before_backout')
    if (p['quarantine_report_sha256']!=q.hashed(report_raw) or source['execution_sha256']!=q.hashed(report_raw)
            or p['quarantine_journal_sha256']!=q.hashed(journal_raw) or p['quarantine_plan_sha256']!=journal['plan_sha256']
            or any(p[k]!=journal[k] for k in ('repair_id','archive_sha256','manifest_sha256','selection_sha256','fence_nonce','fence_sha256','original_inode'))
            or p['configuration_sha256']!=guard.actual['configuration_sha256']
            or p['original_native_sha256']!=q.native_digest(packet['native']) or p['current_inode']!=journal['replacement_inode']
            or q.hashed(snapshot_raw)!=p['current_snapshot_sha256']):raise Error('retry_original_or_snapshot_lineage_changed')
    retained=spool.with_name(journal['retained_name'])
    if host.inode(spool.stat())!=p['current_inode'] or host.inode(retained.stat())!=p['original_inode']:
        raise Error('backout_retry_requires_uncommitted_current_layout')
    original=q.Tree(retained,packet['native'])
    try:
        original.check(retained.name);snapshot,_=current_tree(spool)
        if snapshot!=authority.parse(snapshot_raw) or snapshot['tree_sha256']!=p['current_tree_sha256']:
            raise Error('backout_retry_current_spool_changed')
        guard.evidence({k:v for k,v in guard.actual.items() if k!='buffer_mode'})
    finally:original.close()
    return {'format':'collector-backout-retry-evidence-v1','authority_id':source['id'],'repair_id':source['repair_id'],
            'plan_sha256':source['plan_sha256'],'claim_nonce':claim['claim_nonce'],
            'prior_claim_sha256':q.hashed(json.dumps(claim,sort_keys=True,separators=(',',':')).encode()),
            'signed_sha256':q.hashed(signed_raw),'configuration_sha256':p['configuration_sha256'],'fence_nonce':p['fence_nonce'],
            'fence_sha256':p['fence_sha256'],'original_inode':p['original_inode'],'current_inode':p['current_inode'],
            'current_tree_sha256':p['current_tree_sha256'],'current_snapshot_sha256':p['current_snapshot_sha256'],
            'outcome':'backout_not_observed_keep_fenced','observed_at':observed_at}

def retry_proof(config,binding,root,signed_path,snapshot_path,archive,selection,output):
    signed=authority.external(signed_path,secret=True);envelope=authority.parse(signed)
    source=authority.parse(base64.b64decode(envelope['payload_base64'],validate=True))
    snapshot=authority.external(snapshot_path,1<<20,secret=True)
    p=validate_plan(authority.parse(source['plan_json']))
    with host.CaptureGuard(config,binding,root,p['fence_nonce']) as guard:
        _,spool,_=host.capacity.configuration(guard.config,{k:v for k,v in guard.actual.items() if k!='buffer_mode'})
        artifact_destination(output,spool,root)
        result=retry_evidence_locked(guard,signed,snapshot,archive,selection,host.stamp())
        name='backout-retry-source-'+source['id']+'.json'
        try:previous=host.read_at(guard.control.directory,name)
        except FileNotFoundError:r.raw_publish(guard.control.directory,name,signed)
        else:
            if previous!=signed:raise Error('retained_retry_source_changed')
        write_new(output,q.encoded(result));return result

def root_backout_block(guard,quarantine_id):
    marker=host.read_json(guard.control.directory,'backout-fence-'+quarantine_id+'.json')
    if marker is None:return None
    if (set(marker)!={'format','authority_id','intent_sha256'} or marker.get('format')!='collector-backout-block-v1'
            or not host.canonical_uuid(marker.get('authority_id')) or not isinstance(marker.get('intent_sha256'),str)
            or not host.SHA.fullmatch(marker['intent_sha256'])):raise Error('invalid_permanent_backout_block')
    raw=host.read_at(guard.control.directory,'backout-intent-'+marker['authority_id']+'.json');intent=authority.parse(raw)
    if (q.hashed(raw)!=marker['intent_sha256'] or intent.get('authority_id')!=marker['authority_id']
            or intent.get('repair_id')!=guard.fence['repair_id']
            or authority.parse(intent['source']['plan_json']).get('quarantine_authority_id')!=quarantine_id):
        raise Error('permanent_backout_block_lineage_changed')
    return marker

class Backout:
    def __init__(self,archive,selection,snapshot,retry_evidence=None):
        self.archive=archive;self.selection=selection;self.snapshot=snapshot;self.retry_evidence=retry_evidence;self.original=self.current=None
    def __enter__(self):return self
    def __exit__(self,*args):
        if self.original is not None:self.original.close();self.original=None
        if self.current is not None:self.current.close();self.current=None
    def prepare(self,guard,source,intent):
        if source['operation']!='backout':raise Error('separate_current_backout_authority_required')
        p=validate_plan(authority.parse(source['plan_json']));self.plan=p;identifier=p['quarantine_authority_id']
        journal,journal_raw,report_raw,packet,spool=original_evidence(guard,identifier,self.archive,self.selection)
        snapshot_raw=authority.external(self.snapshot,1<<20,secret=True);snapshot=authority.parse(snapshot_raw)
        if (source['execution_sha256']!=q.hashed(report_raw) or p['quarantine_report_sha256']!=q.hashed(report_raw)
                or p['quarantine_journal_sha256']!=q.hashed(journal_raw) or p['quarantine_plan_sha256']!=journal['plan_sha256']
                or any(p[k]!=journal[k] for k in ('archive_sha256','manifest_sha256','selection_sha256','repair_id','fence_nonce','fence_sha256','original_inode'))
                or p['configuration_sha256']!=guard.actual['configuration_sha256'] or p['current_inode']!=journal['replacement_inode']
                or p['original_native_sha256']!=q.native_digest(packet['native']) or p['current_snapshot_sha256']!=q.hashed(snapshot_raw)
                or p['restore_action']!='restore_original_keep_fenced' or p['duplicate_delivery_status']!='unverified'):
            raise Error('exact_current_backout_plan_required')
        if host.read_json(guard.control.directory,'release-intent.json') is not None:raise Error('abort_pending_release_before_backout')
        retry=source.get('backout_retry')
        if retry is None:
            if self.retry_evidence is not None or host.read_json(guard.control.directory,'backout-fence-'+identifier+'.json') is not None:
                raise Error('backout_already_pending_independent_review_required')
        else:
            if self.retry_evidence is None:raise Error('signed_retry_evidence_required')
            raw=authority.external(self.retry_evidence,4000,secret=True)
            if raw.decode()!=retry['evidence_json'] or q.hashed(raw)!=retry['evidence_sha256']:
                raise Error('signed_retry_evidence_changed')
            previous=host.read_at(guard.control.directory,'backout-retry-source-'+retry['authority_id']+'.json')
            proof=retry_evidence_locked(guard,previous,snapshot_raw,self.archive,self.selection,authority.parse(raw)['observed_at'])
            if q.encoded(proof)!=raw or proof['plan_sha256']!=source['plan_sha256'] or proof['signed_sha256']!=retry['signed_sha256']:
                raise Error('retry_claim_or_current_evidence_changed')
        self.original=q.Tree(spool.with_name(journal['retained_name']),packet['native'])
        actual,native=current_tree(spool)
        if actual!=snapshot or actual['root_inode']!=p['current_inode'] or actual['tree_sha256']!=p['current_tree_sha256']:
            raise Error('current_spool_snapshot_changed')
        self.current=q.Tree(spool,native)
        if self.original.original!=p['original_inode']:raise Error('retained_original_inode_changed')
        self.spool=spool;self.retained=journal['retained_name'];self.snapshot_raw=snapshot_raw
        self.original.check(self.retained);self.current.check(spool.name)
    def execute(self,guard,source,claim):
        directory=guard.control.directory;p=self.plan;committed=False
        def tick():
            if time.monotonic()>=guard.claim_monotonic_deadline or datetime.now(timezone.utc)>=authority.utc(claim['valid_until']):
                raise Error('backout_commit_observed_deadline_uncertain' if committed else 'backout_claim_expired_preserve_both_spools')
            guard.evidence({k:v for k,v in guard.actual.items() if k!='buffer_mode'})
        tick();self.original.check(self.retained,tick,sync=True);self.current.check(self.spool.name,tick,sync=True)
        retry=source.get('backout_retry')
        def retry_check():
            if retry is None:return
            previous=host.read_at(directory,'backout-retry-source-'+retry['authority_id']+'.json')
            raw=authority.external(self.retry_evidence,4000,secret=True)
            proof=retry_evidence_locked(guard,previous,self.snapshot_raw,self.archive,self.selection,authority.parse(retry['evidence_json'])['observed_at'])
            if raw.decode()!=retry['evidence_json'] or q.encoded(proof)!=raw:raise Error('retry_evidence_changed_after_claim')
        retry_check()
        signed='backout-authorization-'+source['id']+'.json';snapshot_name='backout-current-'+source['id']+'.json'
        r.raw_publish(directory,signed,guard.authority_envelope)
        # Current snapshot may exceed the ordinary 64 KiB control-file budget.
        fd=os.open(snapshot_name,os.O_WRONLY|os.O_CREAT|os.O_EXCL|os.O_NOFOLLOW,0o600,dir_fd=directory)
        with os.fdopen(fd,'wb') as stream:stream.write(self.snapshot_raw);stream.flush();os.fsync(stream.fileno())
        os.fsync(directory);tick()
        journal={'format':'collector-local-backout-intent-v1','authority_id':source['id'],'repair_id':source['repair_id'],
                 'source':source,'claim':claim,'configuration_binding':guard.actual,'fence_nonce':guard.nonce,'locks':guard.control.registry['locks'],
                 'fence_sha256':q.hashed(host.read_at(directory,'fence.json')),'fence_inode':list(guard.fence_identity[:2]),
                 'spool_name':self.spool.name,'retained_name':self.retained,'original_inode':p['original_inode'],'current_inode':p['current_inode'],
                 'snapshot_name':snapshot_name,'snapshot_sha256':q.hashed(self.snapshot_raw),'signed_name':signed,
                 'signed_sha256':guard.authority_envelope_sha256,'recorded_at':host.stamp()}
        name='backout-intent-'+source['id']+'.json';host.publish(directory,name,journal)
        block={'format':'collector-backout-block-v1','authority_id':source['id'],'intent_sha256':q.hashed(host.read_at(directory,name))}
        # The first permanent block continues to forbid the old release.
        # Each later attempt has its own immutable commitment lineage.
        root_block='backout-fence-'+p['quarantine_authority_id']+'.json'
        if root_backout_block(guard,p['quarantine_authority_id']) is None:host.publish(directory,root_block,block)
        host.publish(directory,'backout-attempt-block-'+source['id']+'.json',block)
        tick();self.original.check(self.retained,tick);self.current.check(self.spool.name,tick);retry_check();tick()
        q.exchange(self.current.parent,self.spool.name,self.retained)
        committed=True
        os.fsync(self.current.parent)
        tick();self.original.check(self.spool.name,tick);self.current.check(self.retained,tick)
        # No source admission or restart power is granted by this operation.
        result={'format':'collector-local-backout-complete-v1','authority_id':source['id'],'repair_id':source['repair_id'],
                'plan_sha256':source['plan_sha256'],'journal_sha256':q.hashed(host.read_at(directory,name)),'observed_at':host.stamp(),
                'host_execution_status':'backout_committed','original_restored_inode':p['original_inode'],'displaced_current_inode':p['current_inode'],
                'displaced_current_name':self.retained,'original_native_sha256':p['original_native_sha256'],'current_tree_sha256':p['current_tree_sha256'],
                'managed_restart_fenced':True,'local_fence_release_status':'not_performed','replay_delivery_status':'not_started',
                'duplicate_delivery_status':'unverified','service_recovery_status':'unverified','production_ready':False}
        host.publish(directory,'backout-complete-'+source['id']+'.json',result);return result

def inspect(config,binding,root,identifier,archive,selection):
    if not host.canonical_uuid(identifier):raise Error('invalid_backout_authority_id')
    with host.Control(root,binding['collector'],create=False) as control:
        journal=host.read_json(control.directory,'backout-intent-'+identifier+'.json')
    expected={'format','authority_id','repair_id','source','claim','configuration_binding','fence_nonce','locks','fence_sha256','fence_inode',
              'spool_name','retained_name','original_inode','current_inode','snapshot_name','snapshot_sha256','signed_name','signed_sha256','recorded_at'}
    if not isinstance(journal,dict) or set(journal)!=expected or journal.get('format')!='collector-local-backout-intent-v1' or journal.get('authority_id')!=identifier:
        raise Error('exact_backout_intent_required')
    with host.CaptureGuard(config,binding,root,journal['fence_nonce']) as guard:
        source=journal['source'];claim=journal['claim']
        if not isinstance(source,dict) or not isinstance(claim,dict):raise Error('invalid_backout_authority_record')
        p=validate_plan(authority.parse(source['plan_json']))
        _,raw,report,packet,spool=original_evidence(guard,p['quarantine_authority_id'],archive,selection)
        if (source.get('operation')!='backout' or source.get('id')!=identifier or source.get('repair_id')!=guard.fence['repair_id']
                or journal['configuration_binding']!=guard.actual or journal['locks']!=guard.control.registry['locks']
                or journal['spool_name']!=spool.name or journal['retained_name']!='.noc-quarantine-'+p['quarantine_authority_id']
                or journal['snapshot_name']!='backout-current-'+identifier+'.json' or journal['signed_name']!='backout-authorization-'+identifier+'.json'
                or any(journal[k]!=p[k] for k in ('original_inode','current_inode','fence_nonce','fence_sha256'))
                or journal['fence_inode']!=list(guard.fence_identity[:2]) or journal['fence_sha256']!=q.hashed(host.read_at(guard.control.directory,'fence.json'))
                or q.hashed(raw)!=p['quarantine_journal_sha256'] or q.hashed(report)!=p['quarantine_report_sha256']
                or source['execution_sha256']!=p['quarantine_report_sha256'] or source['repair_id']!=p['repair_id']
                or q.native_digest(packet['native'])!=p['original_native_sha256'] or q.hashed(source['plan_json'].encode())!=source['plan_sha256']):
            raise Error('backout_inspection_lineage_changed')
        signed=host.read_at(guard.control.directory,journal['signed_name']);envelope=authority.parse(signed)
        payload=base64.b64decode(envelope['payload_base64'],validate=True)
        receipt=host.read_json(guard.control.directory,'authorization-claim-'+identifier+'.json')
        source_challenge=authority.parse(source['challenge_json'])
        if (q.hashed(signed)!=journal['signed_sha256'] or q.hashed(payload)!=envelope['payload_sha256'] or authority.parse(payload)!=source
                or claim.get('operation')!='backout' or claim.get('authority_id')!=identifier or claim.get('signed_sha256')!=journal['signed_sha256']
                or claim.get('repair_id')!=source['repair_id'] or claim.get('claimed_by')!=source['requested_by']
                or not host.canonical_uuid(claim.get('claim_nonce')) or type(claim.get('source_version')) is not int
                or claim.get('source_version')!=source['source_version'] or type(claim.get('connector_version')) is not int
                or claim.get('connector_version')!=source['source_version']+1
                or source_challenge.get('operation')!='backout' or source_challenge.get('collector_id')!=guard.actual['collector_id']
                or source_challenge.get('fence_nonce')!=guard.nonce or source_challenge.get('fence_sha256')!=journal['fence_sha256']
                or q.hashed(source['challenge_json'].encode())!=source['challenge_sha256'] or claim.get('challenge_sha256')!=source['challenge_sha256']
                or receipt is None or receipt.get('claim')!=claim or receipt.get('configuration_binding')!=guard.actual
                or receipt.get('fence_nonce')!=guard.nonce):raise Error('backout_claim_or_signed_source_changed')
        marker=host.read_json(guard.control.directory,('backout-attempt-block-'+identifier if source.get('backout_retry') is not None else 'backout-fence-'+p['quarantine_authority_id'])+'.json')
        permanent=root_backout_block(guard,p['quarantine_authority_id'])
        journal_raw=host.read_at(guard.control.directory,'backout-intent-'+identifier+'.json')
        if marker is not None and (set(marker)!={'format','authority_id','intent_sha256'} or marker.get('format')!='collector-backout-block-v1'
                or marker.get('authority_id')!=identifier or marker.get('intent_sha256')!=q.hashed(journal_raw)):raise Error('backout_block_lineage_changed')
        snapshot_raw=host.read_at(guard.control.directory,journal['snapshot_name'],1<<20);snapshot=authority.parse(snapshot_raw)
        if q.hashed(snapshot_raw)!=p['current_snapshot_sha256'] or journal['snapshot_sha256']!=p['current_snapshot_sha256']:raise Error('backout_snapshot_changed')
        active=host.inode(spool.stat());retained=host.inode(spool.with_name(journal['retained_name']).stat())
        if (active,retained)==(p['current_inode'],p['original_inode']):outcome='backout_not_observed';original_path=spool.with_name(journal['retained_name']);current_path=spool
        elif (active,retained)==(p['original_inode'],p['current_inode']):outcome='backout_commit_observed';original_path=spool;current_path=spool.with_name(journal['retained_name'])
        else:raise Error('unexpected_backout_inode_mapping')
        original=q.Tree(original_path,packet['native'])
        try:
            original.check(original_path.name);actual,_=current_tree(current_path)
            if actual!=snapshot or actual['tree_sha256']!=p['current_tree_sha256']:raise Error('displaced_current_spool_changed')
            if outcome=='backout_commit_observed' and (marker is None or permanent is None):raise Error('committed_backout_block_missing')
            guard.evidence({k:v for k,v in guard.actual.items() if k!='buffer_mode'})
            return {'format':'collector-local-backout-inspection-v1','authority_id':identifier,'outcome':outcome,'observed_at':host.stamp(),
                    'original_bytes_verified':True,'current_bytes_verified':True,'managed_restart_fenced':True,'mutation_performed':False,
                    'claim_resumed':False,'service_recovery_status':'unverified','production_ready':False}
        finally:original.close()

def main(argv=None):
    parser=argparse.ArgumentParser(description=__doc__);parser.add_argument('operation',choices=['plan','backout','inspect','retry-proof'])
    for name in ('config','control-root','archive','selection','current-snapshot','output','authorization','verifier','public-key','binary','ca','session-file','retry-evidence'):parser.add_argument('--'+name,type=Path)
    for name in ('collector','revision','configuration-sha256','fence-nonce','quarantine-authority-id','authority-id','custody-reference',
                 'authorization-sha256','verifier-sha256','key-id','binary-sha256','fence-observation','api-origin','workspace','installation'):parser.add_argument('--'+name)
    args=parser.parse_args(argv)
    def require(*names):
        if any(getattr(args,n.replace('-','_')) is None for n in names):raise Error('required_backout_arguments_missing')
    try:
        require('config','control-root','archive','selection','collector','revision','configuration-sha256')
        binding={'collector':args.collector,'revision':args.revision,'digest':args.configuration_sha256}
        if args.operation=='retry-proof':
            require('authorization','current-snapshot','output')
            result=retry_proof(args.config,binding,args.control_root,args.authorization,args.current_snapshot,args.archive,args.selection,args.output)
        elif args.operation=='plan':
            require('output','current-snapshot','fence-nonce','quarantine-authority-id','custody-reference')
            _,spool,_=host.capacity.configuration(args.config,{k:v for k,v in host.configuration(args.config,**binding)[1].items() if k!='buffer_mode'})
            artifact_destination(args.output,spool,args.control_root)
            if args.output==args.current_snapshot:raise Error('distinct_plan_and_snapshot_paths_required')
            result=plan(args.config,binding,args.control_root,args.fence_nonce,args.quarantine_authority_id,args.archive,args.selection,args.current_snapshot,args.custody_reference)
            write_new(args.output,q.encoded(result))
        elif args.operation=='inspect':
            require('authority-id');result=inspect(args.config,binding,args.control_root,args.authority_id,args.archive,args.selection)
        else:
            require('current-snapshot','authorization','authorization-sha256','verifier','verifier-sha256','public-key','key-id','binary','binary-sha256','fence-observation','api-origin','ca','session-file','workspace','installation')
            with Backout(args.archive,args.selection,args.current_snapshot,args.retry_evidence) as executor:
                result=authority.claim(args.config,binding,args.control_root,args.authorization,args.authorization_sha256,args.verifier,args.verifier_sha256,
                    args.public_key,args.key_id,args.binary,args.binary_sha256,args.fence_observation,args.api_origin,args.ca,args.session_file,args.workspace,args.installation,executor=executor)
        print(json.dumps(result,sort_keys=True));return 0
    except Error as error:
        print('Collector backout incomplete: '+str(error)+'. Preserve both spools, fence and intent; inspect commitment before another attempt.',file=sys.stderr);return 2
    except (OSError,ValueError,TypeError,KeyError,AttributeError,subprocess.SubprocessError):
        print('Collector backout incomplete. Preserve both spools, fence and authority records; inspect before any retry.',file=sys.stderr);return 2

if __name__=='__main__':sys.exit(main())
