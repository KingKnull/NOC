"""Release image input bounds without registries, credentials or containers."""
from pathlib import Path
import subprocess
import importlib.util
import shutil
from unittest.mock import patch
import tempfile
import unittest

ROOT = Path(__file__).resolve().parents[2]


class ReleaseInputTests(unittest.TestCase):
    def invoke(self, env=None):
        command = ["python3", str(ROOT / "scripts/check-release-inputs.py")]
        if env is not None:
            command += ["--env", str(env)]
        return subprocess.run(command, capture_output=True, text=True, timeout=10)

    def test_reviewed_source_images_and_lockfile_installation(self):
        result = self.invoke()
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertIn("separate release gates", result.stdout)

    def test_explicit_release_overrides_require_digests_and_do_not_echo_values(self):
        with tempfile.TemporaryDirectory() as directory:
            env = Path(directory) / "release.env"
            image = "registry.example.test/atlas@sha256:" + "a" * 64
            env.write_text("NOC_APP_IMAGE=" + image + "\n")
            self.assertEqual(self.invoke(env).returncode, 0)
            for value in ["noc-os:0.1.0", image + "\nNOC_CADDY_IMAGE=mutable:tag", image + "\nNOC_APP_IMAGE=" + image]:
                env.write_text("NOC_APP_IMAGE=" + value + "\nPRIVATE_VALUE=AUDIT_PRIVATE_FIXTURE_ONLY\n")
                result = self.invoke(env)
                self.assertNotEqual(result.returncode, 0)
                self.assertNotIn("AUDIT_PRIVATE_FIXTURE_ONLY", result.stdout + result.stderr)
                self.assertNotIn("mutable:tag", result.stdout + result.stderr)

    def test_symlink_and_oversized_inputs_are_refused(self):
        with tempfile.TemporaryDirectory() as directory:
            env = Path(directory) / "input.env"
            env.write_text("X=" + "a" * 65536)
            self.assertNotEqual(self.invoke(env).returncode, 0)
            link = Path(directory) / "link.env"
            link.symlink_to(env)
            self.assertNotEqual(self.invoke(link).returncode, 0)


class RuntimeInputMutationTests(unittest.TestCase):
    def test_package_snapshot_and_installer_drift_fail_closed(self):
        spec = importlib.util.spec_from_file_location("release_inputs", ROOT / "scripts/check-release-inputs.py")
        module = importlib.util.module_from_spec(spec)
        spec.loader.exec_module(module)
        names = ["Dockerfile", "deployment/compose.yaml", "deployment/release-images.lock.json",
                 "deployment/runtime-snapshot.list", "deployment/runtime-packages.amd64.lock",
                 "deployment/runtime-debs.amd64.sha256", "scripts/install-runtime-packages.sh"]
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            for name in names:
                target = root / name
                target.parent.mkdir(parents=True, exist_ok=True)
                shutil.copyfile(ROOT / name, target)
            with patch.object(module, "ROOT", root):
                self.assertEqual(module.check(), 6)
                for name in names[3:]:
                    target = root / name
                    original = target.read_bytes()
                    target.write_bytes(original + b"unexpected drift\n")
                    with self.assertRaises(ValueError, msg=name):
                        module.check()
                    target.write_bytes(original)
                dockerfile = root / "Dockerfile"
                dockerfile.write_text(dockerfile.read_text() + "\nRUN apt-get update\n")
                with self.assertRaises(ValueError):
                    module.check()
