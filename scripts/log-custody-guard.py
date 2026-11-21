#!/usr/bin/env python3
"""Observe post-baseline log custody changes; never delete/repair source logs.

Linux inotify observes central changes; bounded metadata/prefix checks observe
source disappearance/truncation/replacement. Same-host root/key compromise needs
independent anchors/off-machine backup. Rotation is not proof of an attacker.
"""
import argparse
import ctypes
import datetime
import fcntl
import hashlib
import hmac
import json
import os
from pathlib import Path
import re
import select
import signal
import sqlite3
import stat
import struct
import sys
import time

UUID=re.compile(r'^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$')
ZERO='0'*64
LIMIT=64<<20

def canonical(value):return json.dumps(value,sort_keys=True,separators=(',',':'),ensure_ascii=True).encode()
def now():return datetime.datetime.now(datetime.timezone.utc).isoformat()

def private_read(path,maximum):
    fd=os.open(path,os.O_RDONLY|os.O_NOFOLLOW|os.O_NONBLOCK)
    with os.fdopen(fd,'rb')as source:
        info=os.fstat(source.fileno())
        if not stat.S_ISREG(info.st_mode)or info.st_uid!=os.getuid()or info.st_mode&0o077 or info.st_nlink!=1 or info.st_size>maximum:raise RuntimeError('private_state_invalid')
        raw=source.read(maximum+1)
    if len(raw)>maximum:raise RuntimeError('private_state_over_budget')
    return raw

def exclusive_file(path,data):
    fd=os.open(path,os.O_WRONLY|os.O_CREAT|os.O_EXCL|os.O_NOFOLLOW,0o600)
    with os.fdopen(fd,'wb')as output:output.write(data);output.flush();os.fsync(output.fileno())

def private_stat(path,maximum):
    fd=os.open(path,os.O_RDONLY|os.O_NOFOLLOW|os.O_NONBLOCK)
    try:
        info=os.fstat(fd)
        if not stat.S_ISREG(info.st_mode)or info.st_uid!=os.getuid()or info.st_mode&0o077 or info.st_nlink!=1 or info.st_size>maximum:raise RuntimeError('private_state_invalid')
        return info
    finally:os.close(fd)

class Guard:
    def __init__(self,config):
        self.db=None;self.lock=None
        try:self.initialize(config)
        except Exception:
            if self.db is not None:self.db.close()
            if self.lock is not None:os.close(self.lock)
            raise

    def initialize(self,config):
        self.config=config;self.directory=Path(config['directory']);self.central=Path(config['central_directory'])
        self.sources=[Path(p)for p in config['source_files']]
        if not UUID.fullmatch(config['workspace_id'])or self.central.name!=config['workspace_id']or not self.central.is_absolute()or len(self.sources)>128:raise RuntimeError('invalid_guard_scope')
        for p in[self.directory,self.central]:
            info=p.lstat()
            if not stat.S_ISDIR(info.st_mode)or info.st_uid!=os.getuid()or info.st_mode&0o077 or p.resolve()!=p:raise RuntimeError('private_directory_required')
        if len(set(map(str,self.sources)))!=len(self.sources)or any(not p.is_absolute()or p==self.directory/'events.log'for p in self.sources):raise RuntimeError('invalid_source_scope')
        self.lock=os.open(self.directory/'instance.lock',os.O_RDWR|os.O_CREAT|os.O_NOFOLLOW|os.O_NONBLOCK,0o600)
        info=os.fstat(self.lock)
        if not stat.S_ISREG(info.st_mode)or info.st_uid!=os.getuid()or info.st_mode&0o077 or info.st_nlink!=1:raise RuntimeError('invalid_guard_lock')
        fcntl.flock(self.lock,fcntl.LOCK_EX|fcntl.LOCK_NB)
        key=self.directory/'guard.key';database=self.directory/'index.sqlite';ledger=self.directory/'events.log'
        existing=database.exists()or ledger.exists()and ledger.stat().st_size>0
        if not key.exists():
            if existing:raise RuntimeError('retained_guard_key_missing')
            exclusive_file(key,os.urandom(32))
        self.key=private_read(key,32)
        if len(self.key)!=32:raise RuntimeError('invalid_guard_key')
        if not database.exists()and existing:raise RuntimeError('retained_guard_index_missing')
        if database.is_symlink():raise RuntimeError('invalid_guard_index')
        if database.exists():private_stat(database,1<<30)
        else:exclusive_file(database,b'')
        for suffix in['-wal','-shm']:
            side=Path(str(database)+suffix)
            if side.exists()or side.is_symlink():private_stat(side,1<<30)
        self.db=sqlite3.connect(database)
        self.db.execute('PRAGMA journal_mode=WAL');self.db.execute('PRAGMA synchronous=FULL')
        self.db.execute('CREATE TABLE IF NOT EXISTS files(path TEXT PRIMARY KEY,role TEXT NOT NULL,state TEXT NOT NULL,mac TEXT NOT NULL)')
        self.db.execute('CREATE TABLE IF NOT EXISTS meta(k TEXT PRIMARY KEY,v TEXT NOT NULL)')
        self.binding=hashlib.sha256(canonical(config)).hexdigest()
        row=self.db.execute("SELECT v FROM meta WHERE k='checkpoint'").fetchone()
        self.checkpoint={'binding':self.binding,'count':0,'sequence':0,'head':ZERO}
        if row:
            envelope=json.loads(row[0]);self.checkpoint=envelope['data']
            if not hmac.compare_digest(envelope['mac'],self.mac(self.checkpoint))or self.checkpoint['binding']!=self.binding:raise RuntimeError('guard_checkpoint_integrity_failed')
        elif existing:raise RuntimeError('guard_checkpoint_missing')
        if self.db.execute('SELECT count(*) FROM files').fetchone()[0]!=self.checkpoint['count']:raise RuntimeError('guard_index_census_changed')
        self.save()
        self.verify_ledger()

    def mac(self,value):return hmac.new(self.key,canonical(value),hashlib.sha256).hexdigest()
    def save(self):
        value={'data':self.checkpoint,'mac':self.mac(self.checkpoint)}
        self.db.execute("INSERT OR REPLACE INTO meta VALUES('checkpoint',?)",(json.dumps(value),));self.db.commit()

    def verify_ledger(self,reconcile=True):
        p=self.directory/'events.log'
        if not p.exists():
            if self.checkpoint['sequence']:raise RuntimeError('custody_ledger_missing')
            exclusive_file(p,b'')
        raw=private_read(p,LIMIT);sequence=0;head=ZERO;known_head=ZERO
        for line in raw.splitlines(keepends=True):
            if not line.endswith(b'\n'):raise RuntimeError('custody_ledger_partial_record')
            value=json.loads(line);mac=value.pop('hmac_sha256')
            if value['sequence']!=sequence+1 or value['previous_sha256']!=head or not hmac.compare_digest(mac,self.mac(value)):raise RuntimeError('custody_ledger_integrity_failed')
            sequence+=1;head=mac
            if sequence==self.checkpoint['sequence']:known_head=head
        if sequence<self.checkpoint['sequence']or known_head!=self.checkpoint['head']:raise RuntimeError('custody_ledger_truncated_or_rolled_back')
        if reconcile and sequence>self.checkpoint['sequence']:
            self.checkpoint['sequence']=sequence;self.checkpoint['head']=head;self.save()
        return {'records':sequence,'head_sha256':head,'binding_sha256':self.binding}

    def emit(self,code,path='',severity='warning',**details):
        value={'timestamp':now(),'severity':severity,'message':'ATLAS_LOG_CUSTODY '+code,'event_type':code,
            'workspace_id':self.config['workspace_id'],'path':str(path),'details':details,
            'sequence':self.checkpoint['sequence']+1,'previous_sha256':self.checkpoint['head'],
            'interpretation':'custody observation; rotation/retention/administrator activity require review'}
        mac=self.mac(value);record={**value,'hmac_sha256':mac};line=canonical(record)+b'\n'
        fd=os.open(self.directory/'events.log',os.O_WRONLY|os.O_APPEND|os.O_NOFOLLOW|os.O_NONBLOCK)
        with os.fdopen(fd,'ab')as output:
            info=os.fstat(output.fileno())
            if not stat.S_ISREG(info.st_mode)or info.st_uid!=os.getuid()or info.st_mode&0o077 or info.st_nlink!=1 or info.st_size+len(line)>LIMIT:raise RuntimeError('custody_ledger_capacity_or_identity_failed')
            output.write(line);output.flush();os.fsync(output.fileno())
        self.checkpoint['sequence']+=1;self.checkpoint['head']=mac;self.save()

    def state(self,path):
        row=self.db.execute('SELECT role,state,mac FROM files WHERE path=?',(str(path),)).fetchone()
        if not row:return None
        value={'path':str(path),'role':row[0],'state':json.loads(row[1])}
        if not hmac.compare_digest(row[2],self.mac(value)):raise RuntimeError('guard_index_row_changed')
        return value['state']

    def store(self,path,role,value):
        exists=self.db.execute('SELECT 1 FROM files WHERE path=?',(str(path),)).fetchone()
        if not exists:
            self.checkpoint['count']+=1
            if self.checkpoint['count']>1000000:raise RuntimeError('guard_census_capacity')
        row={'path':str(path),'role':role,'state':value}
        self.db.execute('INSERT OR REPLACE INTO files VALUES(?,?,?,?)',(str(path),role,json.dumps(value,sort_keys=True),self.mac(row)))

    def observe(self,path,role):
        previous=self.state(path)
        try:
            fd=os.open(path,os.O_RDONLY|os.O_NOFOLLOW|os.O_NONBLOCK)
            with os.fdopen(fd,'rb')as source:
                info=os.fstat(source.fileno())
                if not stat.S_ISREG(info.st_mode):raise RuntimeError('not_regular')
                current={'size':info.st_size,'inode':info.st_ino,'device':info.st_dev,'mtime':info.st_mtime_ns}
                if role=='central':
                    if info.st_uid!=os.getuid()or info.st_mode&0o077 or info.st_nlink!=1 or info.st_size>2<<20:raise RuntimeError('protected_file_identity_changed')
                    digest=hashlib.sha256(source.read((2<<20)+1)).hexdigest()
                    expected=(previous or{}).get('expected_sha256',digest)
                    current['expected_sha256']=expected
                    current['issue']='central_original_modified'if digest!=expected else ''
                    current['observed_sha256']=digest
                else:
                    length=min(previous.get('prefix_bytes',0)if previous else 0,info.st_size)
                    prefix=source.read(max(4096,length));current['prefix_bytes']=min(len(prefix),4096)
                    current['prefix_sha256']=hashlib.sha256(prefix[:current['prefix_bytes']]).hexdigest()
                    current['issue']=''
                    if previous:
                        if previous.get('missing'):current['issue']='source_reappeared'
                        elif previous.get('issue')=='source_unreadable':current['issue']='source_reappeared'
                        elif current['inode']!=previous['inode']or current['device']!=previous['device']:current['issue']='source_replaced_or_rotated'
                        elif current['size']<previous['size']:current['issue']='source_truncated'
                        elif length and hashlib.sha256(prefix[:length]).hexdigest()!=previous['prefix_sha256']:current['issue']='source_prefix_rewritten'
        except FileNotFoundError:
            if not previous:return
            current={**previous,'missing':True,'issue':'central_original_missing'if role=='central'else'source_missing'}
        except(OSError,RuntimeError):
            current={**(previous or{}),'issue':'central_original_unreadable'if role=='central'else'source_unreadable'}
        issue=current.get('issue','')
        if previous==current:return
        if issue and(issue!=((previous or{}).get('issue',''))or current.get('observed_sha256')!=(previous or{}).get('observed_sha256')):
            self.emit(issue,path,'critical'if role=='central'else'warning',expected_sha256=current.get('expected_sha256'),observed_sha256=current.get('observed_sha256'))
        elif role=='central'and previous and previous.get('issue')and not issue:self.emit('central_original_restored',path,'notice')
        self.store(path,role,current)

    def baseline(self,progress=None):
        count=0
        for entry in os.scandir(self.central):
            if entry.name.endswith('.log')and UUID.fullmatch(entry.name[:-4]):
                self.observe(Path(entry.path),'central');count+=1
                if count%256==0:
                    self.save()
                    if progress:progress()
        for(path,)in self.db.execute("SELECT path FROM files WHERE role='central'"):
            if not Path(path).exists():self.observe(Path(path),'central')
        for path in self.sources:self.observe(path,'source')
        self.save();self.emit('baseline_complete',self.central,'info',central_originals_observed=count)

    def close(self):
        if getattr(self,'db',None):self.save();self.db.close();self.db=None
        if getattr(self,'lock',None)is not None:os.close(self.lock);self.lock=None

    def run(self):
        libc=ctypes.CDLL(None,use_errno=True)
        fd=libc.inotify_init1(os.O_NONBLOCK|os.O_CLOEXEC)
        if fd<0:raise RuntimeError('inotify_unavailable')
        mask=0x00000002|0x00000004|0x00000008|0x00000040|0x00000080|0x00000100|0x00000200|0x00000400|0x00000800
        watch=libc.inotify_add_watch(fd,os.fsencode(self.central),mask)
        if watch<0:os.close(fd);raise RuntimeError('central_watch_unavailable')
        stop=False
        def stopping(*_):
            nonlocal stop;stop=True
        signal.signal(signal.SIGTERM,stopping);signal.signal(signal.SIGINT,stopping)
        # Atlas publishes via link(temp, final), directory fsync, unlink(temp).
        # Coalesce directory notifications until publication has settled. Checking
        # final immediately at IN_CREATE falsely reports its temporary second link.
        pending={};next_poll=0;next_heartbeat=time.monotonic()+60
        overflow=False
        def drain():
            nonlocal overflow
            while select.select([fd],[],[],0)[0]:
                data=os.read(fd,1<<20);offset=0
                while offset+16<=len(data):
                    wd,kind,_,length=struct.unpack_from('iIII',data,offset);offset+=16
                    name=os.fsdecode(data[offset:offset+length].split(b'\0',1)[0]);offset+=length
                    if kind&0x00004000:
                        self.emit('monitor_event_queue_overflow',self.central,'critical');overflow=True
                    elif kind&(0x00000400|0x00000800|0x00008000):
                        self.emit('central_watch_lost',self.central,'critical');raise RuntimeError('central_watch_lost')
                    elif name.endswith('.log')and UUID.fullmatch(name[:-4]):pending.setdefault(name,time.monotonic()+1)
                if len(pending)>100000:raise RuntimeError('central_pending_capacity')
        try:
            self.baseline(drain);self.emit('monitor_started',self.central,'info',method='inotify central files; source metadata/prefix polling',uid=os.getuid())
            while not stop:
                readable,_,_=select.select([fd],[],[],1)
                if readable:drain()
                if overflow:overflow=False;self.baseline(drain)
                for name,due in list(pending.items()):
                    if time.monotonic()>=due:
                        self.observe(self.central/name,'central');del pending[name]
                if pending or readable:
                    self.save()
                if time.monotonic()>=next_poll:
                    for directory in[self.directory,self.central]:
                        info=directory.lstat()
                        if not stat.S_ISDIR(info.st_mode)or info.st_uid!=os.getuid()or info.st_mode&0o077 or directory.resolve()!=directory:raise RuntimeError('custody_directory_identity_changed')
                    for path in self.sources:self.observe(path,'source')
                    self.save();next_poll=time.monotonic()+2
                if time.monotonic()>=next_heartbeat:
                    self.verify_ledger()
                    self.emit('monitor_heartbeat',self.central,'info',originals_tracked=self.checkpoint['count'])
                    next_heartbeat=time.monotonic()+60
        finally:
            os.close(fd);self.emit('monitor_stopped',self.central,'warning')

def verify_live(config):
    """Authenticate a published ledger against a read-only checkpoint snapshot.

    Does not lock/start another observer, reset state or advance the stored head.
    This is local integrity consistency, not an independent trusted anchor.
    """
    guard=Guard.__new__(Guard);guard.directory=Path(config['directory'])
    if guard.directory.resolve()!=guard.directory:raise RuntimeError('private_directory_required')
    info=guard.directory.lstat()
    if not stat.S_ISDIR(info.st_mode)or info.st_uid!=os.getuid()or info.st_mode&0o077:raise RuntimeError('private_directory_required')
    guard.key=private_read(guard.directory/'guard.key',32)
    if len(guard.key)!=32:raise RuntimeError('invalid_guard_key')
    database=guard.directory/'index.sqlite';private_stat(database,1<<30)
    for suffix in ['-wal','-shm']:
        side=Path(str(database)+suffix)
        if side.exists()or side.is_symlink():private_stat(side,1<<30)
    guard.binding=hashlib.sha256(canonical(config)).hexdigest()
    db=sqlite3.connect(database.as_uri()+'?mode=ro',uri=True)
    try:
        db.execute('PRAGMA query_only=ON')
        row=db.execute("SELECT v FROM meta WHERE k='checkpoint'").fetchone()
        if not row:raise RuntimeError('guard_checkpoint_missing')
        envelope=json.loads(row[0]);guard.checkpoint=envelope['data']
        if not hmac.compare_digest(envelope['mac'],guard.mac(guard.checkpoint))or guard.checkpoint['binding']!=guard.binding:raise RuntimeError('guard_checkpoint_integrity_failed')
        return {**guard.verify_ledger(reconcile=False),'mode':'read_only_live_integrity','checkpoint_sequence':guard.checkpoint['sequence'],'independent_anchor':False}
    finally:db.close()

def main():
    parser=argparse.ArgumentParser(description=__doc__);parser.add_argument('--config',required=True,type=Path);parser.add_argument('--verify-ledger',action='store_true');parser.add_argument('--live',action='store_true');parser.add_argument('--baseline-only',action='store_true');args=parser.parse_args();os.umask(0o077)
    if args.live and(not args.verify_ledger or args.baseline_only):parser.error('--live requires --verify-ledger only')
    guard=None
    try:
        config=json.loads(private_read(args.config,65536))
        if args.live:print(json.dumps(verify_live(config)));return 0
        guard=Guard(config)
        if args.verify_ledger:print(json.dumps(guard.verify_ledger()))
        elif args.baseline_only:guard.baseline();print(json.dumps(guard.verify_ledger()))
        else:guard.run()
    except Exception as error:
        # Do not echo arbitrary filesystem/SQLite exception details into logs.
        print(json.dumps({'timestamp':now(),'severity':'critical','message':'ATLAS_LOG_CUSTODY monitor_unavailable','error_class':type(error).__name__}),file=sys.stderr)
        return 1
    finally:
        if guard is not None:guard.close()
    return 0

if __name__=='__main__':raise SystemExit(main())
