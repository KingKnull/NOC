import importlib.util
from pathlib import Path
import unittest

SPEC=importlib.util.spec_from_file_location('archive',Path(__file__).resolve().parents[2]/'scripts/recover-local-log-archive.py')
A=importlib.util.module_from_spec(SPEC);SPEC.loader.exec_module(A)

class ArchiveTests(unittest.TestCase):
    def test_backfill_preserves_bytes_offsets_and_original_observation_without_forging_native_auth(self):
        event={'event_id':'10000000-0000-4000-8000-000000000001','input_id':'fixture','generation':'20000000-0000-4000-8000-000000000001','observed_at':'2026-11-20T23:00:00.123456789Z','incomplete':False,'mode':'live_recovery','start_offset':9007199254740993,'end_offset':9007199254740997,'raw_base64':'eHl6Cg==','checkpoint':{},'sentinel':{'agent_id':'private-native-proof'}}
        payload=A.archive_input(event,'30000000-0000-4000-8000-000000000001')
        self.assertEqual(payload['raw_base64'],event['raw_base64'])
        metadata=payload['collector_metadata'];self.assertEqual(metadata['collection_mode'],'backfill')
        self.assertEqual(metadata['start_offset'],9007199254740993)
        self.assertEqual(metadata['observed_timestamp'],event['observed_at'])
        self.assertNotIn('sentinel',metadata)
        self.assertEqual(event['mode'],'live_recovery')
    def test_archive_receipt_identity_is_stable_and_source_scoped(self):
        first=A.receipt_id('workspace','source','retained-native:event')
        self.assertEqual(first,A.receipt_id('workspace','source','retained-native:event'))
        self.assertNotEqual(first,A.receipt_id('workspace','other-source','retained-native:event'))

if __name__=='__main__':unittest.main()
