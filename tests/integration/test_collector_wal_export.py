"""Filesystem/capture oracles; native wire compatibility is tested with Telegraf."""
import contextlib
import hashlib
import importlib.util
import io
import json
import os
from pathlib import Path
import shutil
import tarfile
import tempfile
import unittest
from unittest.mock import patch

ROOT=Path(__file__).resolve().parents[2]
spec=importlib.util.spec_from_file_location('collector_wal_export',ROOT/'scripts/export-collector-wal.py')
export=importlib.util.module_from_spec(spec)
spec.loader.exec_module(export)


class CollectorWalExport(unittest.TestCase):
    def setUp(self):
        temporary=tempfile.TemporaryDirectory(prefix='noc-wal-export-test-')
        self.addCleanup(temporary.cleanup)
        self.root=Path(temporary.name)
        self.collector='10000000-0000-4000-8000-000000000001'
        self.revision='a'*64
        self.spool=self.root/'buffer'/self.collector/self.revision
        self.plugin=self.spool/'http-123'
        self.plugin.mkdir(parents=True)
        self.segment=self.plugin/f'{1:020d}'
        # A length-prefixed opaque record. Decoder doubles below isolate file
        # acquisition from decoding; they are not wire compatibility evidence.
        self.segment.write_bytes(b'\x01x')
        self.config=self.root/'telegraf.conf'
        self.config.write_text(f'[global_tags]\nnoc_config_revision="{self.revision}"\n[agent]\nbuffer_strategy="disk"\nbuffer_disk_sync=true\nbuffer_directory="{self.spool}"\n')
        self.binding={'collector_id':self.collector,'config_revision':self.revision,
                      'configuration_sha256':hashlib.sha256(self.config.read_bytes()).hexdigest()}
        self.output=self.root/'capture.tar'
        self.metric={'name':'cpu','tags':{'noc_config_revision':self.revision},'fields':{'usage_idle':75.25},'timestamp':1794510000123456789}

    def capture(self):
        return export.capture(self.config,self.output,self.root/'decoder',self.binding,'b'*64)

    def test_preserves_raw_configuration_segments_and_exact_review_values(self):
        before=self.segment.read_bytes()
        with patch.object(export,'decode',return_value=[self.metric]):
            manifest=self.capture()
        self.assertEqual(self.segment.read_bytes(),before)
        self.assertEqual(self.output.stat().st_mode&0o777,0o600)
        self.assertEqual(manifest['captured_oldest_timestamp_ns'],self.metric['timestamp'])
        self.assertEqual(manifest['live_backlog_age_status'],'unverified')
        self.assertEqual(manifest['source_quiescence'],'not_established')
        with tarfile.open(self.output) as archive:
            self.assertEqual(archive.extractfile('configuration.toml').read(),self.config.read_bytes())
            self.assertEqual(archive.extractfile(manifest['source_files'][0]['archive_name']).read(),before)
            self.assertEqual(json.load(archive.extractfile('batches/000001.json'))['metrics'],[self.metric])

    def test_atomic_publication_refuses_existing_files_directories_and_symlinks(self):
        for kind in ('file','directory','symlink'):
            if kind=='file': self.output.write_bytes(b'keep existing evidence')
            elif kind=='directory': self.output.mkdir()
            else: self.output.symlink_to(self.root/'missing')
            with self.subTest(kind=kind),patch.object(export,'decode',return_value=[self.metric]),self.assertRaises(OSError):
                self.capture()
            if kind=='file': self.assertEqual(self.output.read_bytes(),b'keep existing evidence')
            if kind=='directory':self.output.rmdir()
            else:self.output.unlink()
            self.assertFalse(list(self.root.glob('.noc-wal-export-*')))
        self.assertFalse((self.root/'missing').exists())

    def test_binding_failure_and_destination_inside_buffer_do_not_scan_or_decode(self):
        self.binding['config_revision']='b'*64
        with patch.object(export,'decode',side_effect=AssertionError('must not decode')),self.assertRaises(export.capacity.Unverified):
            self.capture()
        self.binding['config_revision']=self.revision
        self.output=self.spool/'capture.tar'
        with self.assertRaises(export.capacity.Unverified):self.capture()
        self.assertFalse(self.output.exists())

    def test_unsafe_files_and_unresolved_native_recovery_are_never_repaired(self):
        for kind in ('symlink','hardlink','start','fifo','nested'):
            extra=self.plugin/'extra'
            if kind=='symlink':extra.symlink_to(self.root)
            elif kind=='hardlink':os.link(self.segment,extra)
            elif kind=='start':extra=self.plugin/(self.segment.name+'.START');extra.write_bytes(b'preserved crash state')
            elif kind=='fifo':os.mkfifo(extra)
            else:extra.mkdir()
            before=self.segment.read_bytes()
            with self.subTest(kind=kind),patch.object(export,'decode',side_effect=AssertionError('must not decode')),self.assertRaises((export.capacity.Unverified,OSError)):
                self.capture()
            self.assertTrue(extra.exists())
            self.assertEqual(self.segment.read_bytes(),before)
            self.assertFalse(self.output.exists())
            if kind=='nested':extra.rmdir()
            else:extra.unlink()

    def test_changes_during_decode_prevent_publication_without_deleting_source(self):
        for kind in ('content','replacement','addition','configuration'):
            def mutate(*args):
                if kind=='content':self.segment.write_bytes(b'\x01z')
                elif kind=='replacement':
                    # Hold the original open while unlinking: on filesystems that
                    # reuse the freed inode immediately (this was observed on
                    # overlayfs, where every st_* field came back identical), an
                    # unlink+recreate would look byte-for-byte unchanged and the
                    # replacement would be genuinely undetectable. Keeping a
                    # handle open pins the old inode so this is a real
                    # replacement and the oracle tests replacement detection
                    # rather than inode-reuse behaviour.
                    with self.segment.open('rb') as pinned:
                        self.segment.unlink();self.segment.write_bytes(b'\x01x')
                        self.assertTrue(pinned.read())
                elif kind=='addition':(self.plugin/f'{2:020d}').write_bytes(b'\x01y')
                else:self.config.write_bytes(self.config.read_bytes()+b'# changed\n')
                return [self.metric]
            with self.subTest(kind=kind),patch.object(export,'decode',side_effect=mutate),self.assertRaises(export.capacity.Unverified):
                self.capture()
            self.assertFalse(self.output.exists())
            self.segment.write_bytes(b'\x01x')
            if (self.plugin/f'{2:020d}').exists():(self.plugin/f'{2:020d}').unlink()
            if kind=='configuration':self.config.write_bytes(self.config.read_bytes().split(b'# changed')[0])

    def test_gaps_truncation_count_mismatch_and_unsupported_records_leave_no_artifact(self):
        (self.plugin/f'{3:020d}').write_bytes(b'\x01y')
        with self.assertRaises(export.capacity.Unverified):self.capture()
        (self.plugin/f'{3:020d}').unlink()
        for raw in (b'\x80',b'\x81\x00x',b'\x02x',b'\x00'):
            self.segment.write_bytes(raw)
            with self.subTest(raw=raw),self.assertRaises(export.capacity.Unverified):self.capture()
        self.segment.write_bytes(b'\x01x')
        with patch.object(export,'decode',return_value=[]),self.assertRaises(export.capacity.Unverified):self.capture()
        with patch.object(export,'decode',side_effect=export.capacity.Unverified('unsupported_tracking_metric')),self.assertRaises(export.capacity.Unverified):self.capture()
        self.assertFalse(self.output.exists())

    def test_empty_initialized_capture_has_null_clocks_and_does_not_claim_live_queue_empty(self):
        self.segment.write_bytes(b'')
        with patch.object(export,'decode',return_value=[]):manifest=self.capture()
        self.assertEqual(manifest['native_record_count'],0)
        self.assertIsNone(manifest['captured_oldest_timestamp_ns'])
        self.assertEqual(manifest['live_queue_empty_status'],'unverified')
        self.assertEqual(manifest['serialized_batch_count'],0)

    def test_batches_respect_review_bytes_and_preserve_duplicates_and_zero_values(self):
        metrics=[self.metric|{'fields':{'value':0,'text':'x'*4000}} for _ in range(101)]
        batches=export.batch_files(metrics)
        self.assertTrue(all(len(raw)<=65536 for raw in batches))
        self.assertEqual([m for raw in batches for m in json.loads(raw)['metrics']],metrics)
        with self.assertRaises(export.capacity.Unverified):export.batch_files([self.metric|{'fields':{'huge':'x'*65536}}])

    def test_failed_child_inventory_closes_all_acquired_descriptors(self):
        initial={self.plugin.name:export.identity(self.plugin.stat())}
        before=set(os.listdir('/proc/self/fd'))
        with patch.object(export,'inventory',side_effect=[initial,export.capacity.Unverified('native_file_budget')]):
            with self.assertRaises(export.capacity.Unverified):self.capture()
        self.assertEqual(set(os.listdir('/proc/self/fd')),before)
        self.assertFalse(self.output.exists())

    def test_replaced_spool_path_cannot_publish_old_open_directory_as_current_capture(self):
        preserved=self.spool.with_name('preserved')
        def replace(*args):
            self.spool.rename(preserved)
            self.plugin.mkdir(parents=True)
            self.segment.write_bytes(b'\x01y')
            return [self.metric]
        with patch.object(export,'decode',side_effect=replace),self.assertRaises(export.capacity.Unverified):
            self.capture()
        self.assertEqual((preserved/self.plugin.name/self.segment.name).read_bytes(),b'\x01x')
        self.assertEqual(self.segment.read_bytes(),b'\x01y')
        self.assertFalse(self.output.exists())

    def test_failed_archive_write_removes_temporary_and_never_publishes(self):
        with patch.object(export.tarfile.TarFile,'addfile',side_effect=OSError('storage exhausted')):
            with self.assertRaises(OSError):export.publish(self.output,{'manifest.json':b'{}'})
        self.assertFalse(self.output.exists())
        self.assertFalse(list(self.root.glob('.noc-wal-export-*')))

    def test_decoder_executes_hashed_inode_despite_path_replacement(self):
        # Harmless ELF controls isolate execution identity from wire decoding.
        binary=self.root/'decoder'
        shutil.copyfile('/usr/bin/true',binary)
        binary.chmod(0o755)
        digest=hashlib.sha256(binary.read_bytes()).hexdigest()
        popen=export.subprocess.Popen
        def replace_path(*args,**kwargs):
            self.assertEqual(kwargs['executable'],f"/proc/self/fd/{kwargs['pass_fds'][0]}")
            replacement=self.root/'replacement'
            shutil.copyfile('/usr/bin/false',replacement)
            replacement.chmod(0o755)
            replacement.replace(binary)
            return popen(*args,**kwargs)
        with patch.object(export.subprocess,'Popen',side_effect=replace_path):
            with self.assertRaisesRegex(export.capacity.Unverified,'decoder_changed_during_capture'):
                export.decode(binary,digest,b'',self.revision)

    def test_decoder_hash_and_write_permissions_fail_before_execution(self):
        binary=self.root/'decoder'
        shutil.copyfile('/usr/bin/true',binary)
        digest=hashlib.sha256(binary.read_bytes()).hexdigest()
        for mode,expected_digest in ((0o775,digest),(0o755,'b'*64)):
            binary.chmod(mode)
            with self.subTest(mode=mode),patch.object(export.subprocess,'Popen',side_effect=AssertionError('must not execute')):
                with self.assertRaises(export.capacity.Unverified):export.decode(binary,expected_digest,b'',self.revision)


if __name__=='__main__':unittest.main()
