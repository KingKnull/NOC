"""Recovery evidence must preserve source progress and distinguish it from delivery."""
import importlib.util
from pathlib import Path
import unittest

ROOT = Path(__file__).resolve().parents[2]
spec = importlib.util.spec_from_file_location('publication_runner', ROOT / 'scripts/run-sentinel-publication-crashes.py')
runner = importlib.util.module_from_spec(spec)
spec.loader.exec_module(runner)


class LogPublicationEvidence(unittest.TestCase):
    def cases(self):
        return [dict(family=f, target=t, phase=p, events=runner.log_expected(t,p), opened=True,
                     stopped_state_confirmed=True, writer_reaped=True, stopped_originals_unchanged=True,
                     unacknowledged_originals_preserved=True, producer_preserved=True, restart_stable=True,
                     history_authorized=True, cursor_progress_validated=True, ack_boundary_validated=True,
                     failure_signal='SIGKILL', inspection_exit=0)
                for f,t,p in sorted(runner.log_tuples())]

    def test_every_file_and_journal_boundary_required_once(self):
        cases=self.cases()
        self.assertEqual(len(cases),142)
        self.assertTrue(runner.qualify_logs(cases))
        for i in range(len(cases)):
            self.assertFalse(runner.qualify_logs(cases[:i]+cases[i+1:]))
        self.assertFalse(runner.qualify_logs(cases[:-1]+cases[:1]))
        self.assertFalse(runner.qualify_checkpoints(cases))
        self.assertFalse(runner.qualify_baseline(cases))

    def test_failed_cursor_original_or_orphan_cannot_qualify(self):
        cases=self.cases()
        for key,value in [('opened',False),('stopped_state_confirmed',False),('writer_reaped',False),
                          ('stopped_originals_unchanged',False),('unacknowledged_originals_preserved',False),
                          ('producer_preserved',False),('restart_stable',False),('history_authorized',False),
                          ('cursor_progress_validated',False),('ack_boundary_validated',False),
                          ('failure_signal','SIGTERM'),('inspection_exit',143),('events',999)]:
            with self.subTest(field=key):
                self.assertFalse(runner.qualify_logs([dict(cases[0],**{key:value})]+cases[1:]))

    def test_cursor_progress_is_not_ack_proof(self):
        for target in ['checkpoint','repair','recover','duplicate','history','begin','begin-recover']:
            self.assertEqual(runner.log_expected(target,'directory_synced'),2)
        self.assertEqual(runner.log_expected('ack','before_ack_unlink'),2)
        self.assertEqual(runner.log_expected('ack','ack_unlinked'),1)
        self.assertEqual(runner.log_expected('ack','ack_directory_synced'),1)

    def test_source_observers_are_absent_from_product(self):
        for path,instrument in [('backend/internal/logcollector/publication.go',runner.instrument_log_anonymous),
                                ('backend/internal/logcollector/store.go',runner.instrument_log_ack)]:
            original=(ROOT/path).read_text()
            self.assertNotIn('observeLogPublication(',original)
            self.assertNotIn('ATLAS_PUBLICATION_',original)
            self.assertIn('observeLogPublication(',instrument(original))
        with self.assertRaises(ValueError):
            runner.instrument_log_ack('changed implementation')


if __name__=='__main__':
    unittest.main()
