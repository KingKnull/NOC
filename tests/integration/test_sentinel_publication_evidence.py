"""A controlled baseline failure is evidence, not successful recovery."""
import importlib.util
from pathlib import Path
import unittest

ROOT = Path(__file__).resolve().parents[2]
spec = importlib.util.spec_from_file_location("publication_runner", ROOT / "scripts/run-sentinel-publication-crashes.py")
runner = importlib.util.module_from_spec(spec)
spec.loader.exec_module(runner)


class PublicationEvidence(unittest.TestCase):
    def cases(self):
        return [dict(family=f, target=t, phase=p, opened=runner.baseline_opens(t,p), error="integrity",
                     stopped_state_confirmed=True, writer_reaped=True, stopped_originals_unchanged=True,
                     first_admitted_original_preserved=True, failure_signal="SIGKILL", inspection_exit=0,
                     failed_inspection_preserved=True)
                for f in runner.FAMILIES for t, phases in runner.PHASES.items() for p in phases]

    def test_baseline_requires_every_boundary_and_preserved_failure(self):
        cases=self.cases()
        self.assertTrue(runner.qualify_baseline(cases))
        for missing in range(len(cases)):
            self.assertFalse(runner.qualify_baseline(cases[:missing]+cases[missing+1:]))
        self.assertFalse(runner.qualify_baseline(cases[:-1]+cases[:1]))
        for key,value in [('writer_reaped',False),('failure_signal','SIGTERM'),('inspection_exit',143),
                          ('stopped_originals_unchanged',False),('first_admitted_original_preserved',False),
                          ('stopped_state_confirmed',False),('opened',False)]:
            with self.subTest(field=key):
                self.assertFalse(runner.qualify_baseline([dict(cases[0],**{key:value})]+cases[1:]))
        bad=[dict(c) for c in cases];bad[1]['failed_inspection_preserved']=False
        self.assertFalse(runner.qualify_baseline(bad))

    def test_instrumentation_refuses_changed_or_duplicate_syscall_boundaries(self):
        with self.assertRaises(ValueError):
            runner.replace_once('changed implementation','old','observed')
        with self.assertRaises(ValueError):
            runner.replace_once('old old','old','observed')

    def test_anonymous_record_evidence_does_not_qualify_checkpoint_failures_as_recovered(self):
        cases=[dict(family=f,target=t,phase=p,opened=t=='record' or runner.baseline_opens(t,p),error='integrity',
                    stopped_state_confirmed=True,writer_reaped=True,stopped_originals_unchanged=True,
                    first_admitted_original_preserved=True,failure_signal='SIGKILL',inspection_exit=0,
                    failed_inspection_preserved=True)
               for f in ['metrics','software'] for t,names in runner.ANONYMOUS_PHASES.items() for p in names]
        self.assertTrue(runner.qualify_anonymous_records(cases))
        self.assertFalse(runner.qualify_baseline(cases))
        self.assertFalse(runner.qualify_anonymous_records(cases[:-1]))
        failed=[dict(c) for c in cases];failed[0]['opened']=False
        self.assertFalse(runner.qualify_anonymous_records(failed))


if __name__ == '__main__':
    unittest.main()
