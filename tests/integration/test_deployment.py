import json
import os
from pathlib import Path
import shutil
import subprocess
import tempfile
import unittest

ROOT = Path(__file__).resolve().parents[2]
NODE = os.environ.get("NOC_NODE") or shutil.which("node")


@unittest.skipUnless(NODE and shutil.which("openssl"), "Node 24 and OpenSSL are required")
class DeploymentConfiguration(unittest.TestCase):
    def test_configuration_produces_consistent_private_identity_and_tls(self):
        with tempfile.TemporaryDirectory(prefix="noc-deploy-") as temp:
            output = Path(temp) / "deployment"
            command = [NODE, str(ROOT / "deployment/configure.mjs"), "--output", str(output),
                       "--host", "noc.test.lan", "--identity-host", "identity.test.lan", "--port", "8443"]
            run = subprocess.run(command, text=True, capture_output=True, timeout=30)
            self.assertEqual(run.returncode, 0, run.stderr)
            secrets = output / "secrets"
            token = (secrets / "oidc_client_secret").read_text().strip()
            realm = json.loads((output / "realm.json").read_text())
            client = realm["clients"][0]
            self.assertEqual(client["secret"], token)
            self.assertEqual(client["redirectUris"], ["https://noc.test.lan:8443/auth/callback"])
            self.assertFalse(client["directAccessGrantsEnabled"])
            self.assertNotIn(token, run.stdout + run.stderr)
            paging_tokens = [(secrets / name).read_text().strip() for name in (
                "paging_token", "fallback_paging_token", "paging_callback_token", "fallback_paging_callback_token")]
            self.assertEqual(len(set(paging_tokens)), 4)
            metrics_token = (secrets / "metrics_token").read_text().strip()
            self.assertGreaterEqual(len(metrics_token), 24)
            self.assertNotIn(metrics_token, paging_tokens)
            self.assertNotIn(metrics_token, run.stdout + run.stderr)
            for secret in paging_tokens:
                self.assertGreaterEqual(len(secret), 24)
                self.assertNotIn(secret, run.stdout + run.stderr)
            self.assertEqual(output.stat().st_mode & 0o777, 0o700)
            self.assertEqual(secrets.stat().st_mode & 0o777, 0o700)
            verified = subprocess.run(["openssl", "verify", "-CAfile", str(secrets / "root.crt"),
                                       "-verify_hostname", "identity.test.lan", str(secrets / "site.crt")],
                                      capture_output=True, text=True, timeout=10)
            self.assertEqual(verified.returncode, 0, verified.stderr)
            second = subprocess.run(command, capture_output=True, text=True, timeout=10)
            self.assertNotEqual(second.returncode, 0)
            self.assertEqual((secrets / "oidc_client_secret").read_text().strip(), token)

    def test_invalid_hostname_rejected_before_writing(self):
        with tempfile.TemporaryDirectory(prefix="noc-deploy-") as temp:
            output = Path(temp) / "deployment"
            run = subprocess.run([NODE, str(ROOT / "deployment/configure.mjs"), "--output", str(output),
                                  "--host", "bad;hostname"], capture_output=True, text=True, timeout=10)
            self.assertNotEqual(run.returncode, 0)
            self.assertFalse(output.exists())
