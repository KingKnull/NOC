import importlib.util
import json
import os
from pathlib import Path
import sqlite3
import subprocess
import tempfile
import time
import unittest

ROOT=Path(__file__).resolve().parents[2]
SPEC=importlib.util.spec_from_file_location('custody',ROOT/'scripts/log-custody-guard.py')
C=importlib.util.module_from_spec(SPEC);SPEC.loader.exec_module(C)

class CustodyTests(unittest.TestCase):
    def setUp(self):
        self.temp=tempfile.TemporaryDirectory();self.addCleanup(self.temp.cleanup);root=Path(self.temp.name)
        self.directory=root/'guard';self.directory.mkdir(mode=0o700)
        self.central=root/'10000000-0000-4000-8000-000000000001';self.central.mkdir(mode=0o700)
        self.original=self.central/'20000000-0000-4000-8000-000000000001.log';self.original.write_bytes(b'labelled fixture ciphertext');self.original.chmod(0o600)
        self.source=root/'source.log';self.source.write_bytes(b'prefix\n');self.source.chmod(0o600)
        self.config={'directory':str(self.directory),'central_directory':str(self.central),'workspace_id':self.central.name,'source_files':[str(self.source)]}
        self.guard=C.Guard(self.config);self.addCleanup(self.cleanup_guard)
        self.guard.baseline()
    def cleanup_guard(self):
        if self.guard:self.guard.close();self.guard=None
    def events(self):return[json.loads(line)for line in(self.directory/'events.log').read_text().splitlines()]
    def test_deleted_original_is_reported_and_exact_restore_keeps_old_hash(self):
        expected=self.guard.state(self.original)['expected_sha256'];raw=self.original.read_bytes()
        self.original.unlink();self.guard.observe(self.original,'central');self.guard.save()
        self.assertEqual(self.events()[-1]['event_type'],'central_original_missing')
        self.original.write_bytes(raw);self.original.chmod(0o600);self.guard.observe(self.original,'central');self.guard.save()
        self.assertEqual(self.events()[-1]['event_type'],'central_original_restored')
        self.assertEqual(self.guard.state(self.original)['expected_sha256'],expected)
        self.assertEqual(self.guard.verify_ledger()['records'],3)
    def test_modified_original_is_never_silently_rebaselined(self):
        expected=self.guard.state(self.original)['expected_sha256']
        self.original.write_bytes(b'modified fixture ciphertext');self.guard.observe(self.original,'central');self.guard.save()
        count=len(self.events());self.guard.observe(self.original,'central');self.guard.save()
        self.assertEqual(self.events()[-1]['event_type'],'central_original_modified')
        self.assertEqual(len(self.events()),count)
        self.assertEqual(self.guard.state(self.original)['expected_sha256'],expected)
    def test_normal_append_is_not_tampering_but_truncation_and_rewrite_are_recorded(self):
        with self.source.open('ab')as output:output.write(b'normal append\n')
        self.guard.observe(self.source,'source');self.guard.save();self.assertEqual(len(self.events()),1)
        self.source.write_bytes(b'new\n');self.guard.observe(self.source,'source');self.guard.save()
        self.assertEqual(self.events()[-1]['event_type'],'source_truncated')
        self.source.write_bytes(b'bad\n');self.guard.observe(self.source,'source');self.guard.save()
        self.assertEqual(self.events()[-1]['event_type'],'source_prefix_rewritten')
    def test_offline_deletion_is_found_against_retained_index_after_restart(self):
        self.cleanup_guard();self.original.unlink();self.guard=C.Guard(self.config);self.guard.baseline()
        self.assertIn('central_original_missing',[e['event_type']for e in self.events()])
    def test_ledger_edit_or_truncation_fails_without_reset(self):
        self.cleanup_guard();path=self.directory/'events.log';raw=path.read_bytes();value=json.loads(raw);value['event_type']='forged';path.write_text(json.dumps(value)+'\n')
        with self.assertRaises(RuntimeError):C.Guard(self.config)
        self.assertIn('forged',path.read_text())
        path.write_bytes(b'')
        with self.assertRaisesRegex(RuntimeError,'truncated_or_rolled_back'):C.Guard(self.config)
    def test_live_verification_while_active_does_not_rewrite_checkpoint(self):
        self.guard.emit('fixture_integrity')
        before=(self.directory/'index.sqlite').read_bytes();head=self.guard.checkpoint.copy()
        result=C.verify_live(self.config)
        self.assertEqual(result['records'],2);self.assertEqual(result['checkpoint_sequence'],2)
        self.assertFalse(result['independent_anchor'])
        self.assertEqual(head,self.guard.checkpoint)
        self.assertEqual(before,(self.directory/'index.sqlite').read_bytes())
    def test_missing_retained_key_is_not_regenerated(self):
        self.cleanup_guard();key=self.directory/'guard.key';key.unlink()
        with self.assertRaisesRegex(RuntimeError,'retained_guard_key_missing'):C.Guard(self.config)
        self.assertFalse(key.exists())
    def test_index_row_deletion_or_edit_is_detected(self):
        self.guard.db.execute('DELETE FROM files WHERE path=?',(str(self.original),));self.guard.db.commit()
        self.cleanup_guard()
        with self.assertRaisesRegex(RuntimeError,'guard_index_census_changed'):C.Guard(self.config)
    def test_symlink_original_is_not_followed(self):
        self.original.unlink();self.original.symlink_to(self.source);before=self.source.read_bytes()
        self.guard.observe(self.original,'central');self.guard.save()
        self.assertEqual(self.events()[-1]['event_type'],'central_original_unreadable')
        self.assertEqual(self.source.read_bytes(),before)

    def test_initially_unreadable_original_can_be_observed_after_restart(self):
        path=self.central/'30000000-0000-4000-8000-000000000001.log'
        path.symlink_to(self.source);self.guard.observe(path,'central');self.guard.save();self.cleanup_guard()
        path.unlink();path.write_bytes(b'first readable fixture');path.chmod(0o600)
        self.guard=C.Guard(self.config);self.guard.baseline()
        self.assertEqual(self.guard.state(path)['expected_sha256'],C.hashlib.sha256(path.read_bytes()).hexdigest())

    def test_running_monitor_coalesces_two_link_publication_and_detects_later_delete(self):
        self.cleanup_guard();config=self.directory/'config.json';config.write_text(json.dumps(self.config));config.chmod(0o600)
        child=subprocess.Popen(['python3',str(ROOT/'scripts/log-custody-guard.py'),'--config',str(config)],stdout=subprocess.DEVNULL,stderr=subprocess.PIPE)
        try:
            deadline=time.monotonic()+10
            while not any(e['event_type']=='monitor_started'for e in self.events()):
                if child.poll()is not None:self.fail('monitor failed')
                if time.monotonic()>deadline:self.fail('monitor startup deadline')
                time.sleep(.05)
            final=self.central/'40000000-0000-4000-8000-000000000001.log';temporary=self.central/('.publish-'+final.stem)
            temporary.write_bytes(b'published fixture');temporary.chmod(0o600);os.link(temporary,final);time.sleep(.2);temporary.unlink();time.sleep(2)
            self.assertFalse(any(e['path']==str(final)for e in self.events()))
            final.unlink();deadline=time.monotonic()+5
            while not any(e['path']==str(final)and e['event_type']=='central_original_missing'for e in self.events()):
                if time.monotonic()>deadline:self.fail('missing original not reported')
                time.sleep(.1)
        finally:
            child.terminate();child.communicate(timeout=10)

if __name__=='__main__':unittest.main()
