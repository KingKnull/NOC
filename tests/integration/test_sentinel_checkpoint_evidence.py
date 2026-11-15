"""Reject incomplete recovery evidence without turning observations into release qualification."""
import importlib.util
from pathlib import Path
import unittest

ROOT = Path(__file__).resolve().parents[2]
spec = importlib.util.spec_from_file_location("publication_runner", ROOT / "scripts/run-sentinel-publication-crashes.py")
runner = importlib.util.module_from_spec(spec)
spec.loader.exec_module(runner)


class CheckpointEvidence(unittest.TestCase):
    def cases(self):
        cases = []
        for family, target, phase in sorted(runner.checkpoint_tuples()):
            events, ack = runner.checkpoint_expected(target, phase)
            cases.append(dict(family=family, target=target, phase=phase, opened=True, events=events,
                              last_acknowledged=ack, next_sequence=2 if target == 'record' and events == 1 else 3,
                              failure_signal='SIGKILL', inspection_exit=0, stopped_state_confirmed=True,
                              writer_reaped=True, stopped_originals_unchanged=True, unacknowledged_originals_preserved=True,
                              acknowledged_head_reconciled=True, producer_preserved=True, restart_stable=True, history_authorized=True))
        return cases

    def test_all_boundaries_required_once(self):
        cases = self.cases()
        self.assertEqual(len(cases), 124)
        self.assertTrue(runner.qualify_checkpoints(cases))
        for i in range(len(cases)):
            self.assertFalse(runner.qualify_checkpoints(cases[:i] + cases[i+1:]))
        self.assertFalse(runner.qualify_checkpoints(cases[:-1] + cases[:1]))
        self.assertFalse(runner.qualify_anonymous_records(cases))
        self.assertFalse(runner.qualify_baseline(cases))

    def test_recovery_cannot_ignore_original_ack_sequence_or_orphan(self):
        cases = self.cases()
        for key, value in [('opened', False), ('writer_reaped', False), ('failure_signal', 'SIGTERM'),
                           ('inspection_exit', 143), ('stopped_originals_unchanged', False),
                           ('unacknowledged_originals_preserved', False), ('stopped_state_confirmed', False),
                           ('acknowledged_head_reconciled', False), ('producer_preserved', False),
                           ('restart_stable', False), ('history_authorized', False), ('events', 500), ('next_sequence', 500), ('last_acknowledged', 500)]:
            with self.subTest(field=key):
                self.assertFalse(runner.qualify_checkpoints([dict(cases[0], **{key: value})] + cases[1:]))

    def test_checkpoint_ack_before_link_remains_unacknowledged(self):
        for phase in ['before_create', 'created', 'partial_written', 'written', 'file_synced', 'before_publish']:
            self.assertEqual(runner.checkpoint_expected('ack', phase), (2, 0))
        for phase in ['linked', 'entry_synced', 'before_commit', 'renamed', 'directory_synced']:
            self.assertEqual(runner.checkpoint_expected('ack', phase), (1, 1))
        self.assertEqual(runner.checkpoint_expected('ack-cleanup', 'ack_unlinked'), (1, 1))

    def test_observers_stay_in_frozen_copy_and_reject_changed_boundaries(self):
        for path, instrument in [('backend/internal/spoolpublish/publication.go', runner.instrument_checkpoint),
                                 ('backend/internal/sentinel/anonymous_publication.go', runner.instrument_anonymous),
                                 ('backend/internal/sentinel/records_outbox.go', runner.instrument_ack_cleanup)]:
            original = (ROOT / path).read_text()
            self.assertNotIn('ATLAS_PUBLICATION_', original)
            self.assertNotIn('observePublication(', original)
            self.assertIn('observePublication(', instrument(original))
        with self.assertRaises(ValueError):
            runner.instrument_checkpoint('changed writer')


if __name__ == '__main__':
    unittest.main()
