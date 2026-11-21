import importlib.util
from pathlib import Path
import unittest

SPEC=importlib.util.spec_from_file_location('audit_profile',Path(__file__).resolve().parents[2]/'scripts/prepare-log-audit.py')
A=importlib.util.module_from_spec(SPEC);SPEC.loader.exec_module(A)

class AuditProfileTests(unittest.TestCase):
    def test_additive_rules_keep_root_senders_and_avoid_all_original_writes(self):
        text=A.rules(['/var/log','/srv/atlas/originals','/srv/atlas/custody'])
        self.assertIn('-S kill,tkill,tgkill,pidfd_send_signal',text)
        self.assertIn('-F a2&=512',text)
        self.assertIn('-S unlink,unlinkat,rename,renameat,renameat2,rmdir',text)
        self.assertNotIn('-D',text);self.assertNotIn('-e 2',text);self.assertNotIn('auid>=',text)
        self.assertNotIn('-F dir=/srv/atlas/originals -F perm=wa',text)
        self.assertNotIn('-F dir=/srv/atlas/custody -F perm=wa',text)
        self.assertIn('-F path=/srv/atlas/custody/guard.key -F perm=wa',text)
    def test_rule_injection_and_ambiguous_paths_are_rejected(self):
        for path in ['/srv/log\n-D','/srv/log -k bad','relative','/srv/../etc']:
            with self.subTest(path=path),self.assertRaises(ValueError):A.rules([path])

if __name__=='__main__':unittest.main()
