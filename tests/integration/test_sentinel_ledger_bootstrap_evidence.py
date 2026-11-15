import importlib.util
from pathlib import Path
import unittest
ROOT=Path(__file__).resolve().parents[2]
spec=importlib.util.spec_from_file_location('ledger_runner',ROOT/'scripts/run-sentinel-ledger-bootstrap-crashes.py')
runner=importlib.util.module_from_spec(spec);spec.loader.exec_module(runner)
class LedgerEvidenceTests(unittest.TestCase):
 def valid(self,mode):
  cases=[]
  for f,m,t,p in sorted(runner.expected_cases(mode)):
   opened=mode!='baseline' or p in ['before_write','written','synced']
   cases.append(dict(family=f,mode=m,target=t,phase=p,writer_reaped=True,stopped_state_confirmed=True,stopped_files_unchanged=True,initial_bytes_preserved=True,identity_preserved=True,failure_exit=-9,inspection_exit=0,accounting_initial_preserved=True,opened=opened,events=0,restart_stable=True,completion_marker_validated=True,never_used_state_verified=True,failed_inspection_preserved=True,error='fixture' if not opened else None))
  return cases
 def test_complete_and_unique(self):
  for mode,n in [('baseline',18),('fixed',36)]:
   rows=self.valid(mode);self.assertEqual(len(rows),n);self.assertTrue(runner.qualify(rows,mode));self.assertFalse(runner.qualify(rows[:-1],mode));rows[-1]=rows[0];self.assertFalse(runner.qualify(rows,mode))
 def test_failed_inspection_is_not_a_passing_fixed_path(self):
  rows=self.valid('baseline');self.assertFalse(runner.qualify(rows,'fixed'))
  rows=self.valid('fixed');rows[0]['opened']=False;self.assertFalse(runner.qualify(rows))
 def test_preservation_and_reaping_required(self):
  for field in ['writer_reaped','stopped_state_confirmed','stopped_files_unchanged','initial_bytes_preserved','identity_preserved','restart_stable','completion_marker_validated','never_used_state_verified']:
   rows=self.valid('fixed');rows[0][field]=False;self.assertFalse(runner.qualify(rows))
