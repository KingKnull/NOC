"""TEL-021: real single-node store, synthetic normalized samples (no Telegraf)."""
import json
import os
from pathlib import Path
import socket
import subprocess
import tempfile
import time
import unittest
from urllib.error import URLError
from urllib.parse import urlencode
from urllib.request import ProxyHandler, build_opener
from uuid import uuid4


@unittest.skipUnless(os.environ.get('NOC_TEST_VM_REPLAY_BIN'),
                     'set NOC_TEST_VM_REPLAY_BIN to the disposable VictoriaMetrics binary')
class TelemetryStoreReplay(unittest.TestCase):
    def test_late_and_duplicate_samples_across_restart(self):
        binary = Path(os.environ['NOC_TEST_VM_REPLAY_BIN']).resolve(strict=True)
        with tempfile.TemporaryDirectory(prefix='noc-store-replay-') as directory:
            opener = build_opener(ProxyHandler({}))
            labels = {'__name__': 'tel021_fixture', 'run': uuid4().hex}
            newest = time.time_ns() // 1_000_000 - 60_000
            oldest = newest - 10_000
            expected = []
            for phase in ('initial', 'replay', 'reopen'):
                with socket.socket() as sock:
                    sock.bind(('127.0.0.1', 0))
                    port = sock.getsockname()[1]
                origin = f'http://127.0.0.1:{port}'
                with subprocess.Popen([str(binary), f'-storageDataPath={directory}',
                                       f'-httpListenAddr=127.0.0.1:{port}', '-dedup.minScrapeInterval=1ms',
                                       '-memory.allowedBytes=67108864'], stdout=subprocess.DEVNULL,
                                      stderr=subprocess.DEVNULL) as proc:
                    try:
                        deadline = time.monotonic() + 15
                        while True:
                            self.assertIsNone(proc.poll(), f'store exited during {phase}')
                            try:
                                with opener.open(origin + '/health', timeout=1) as response:
                                    self.assertEqual(response.status, 200)
                                break
                            except URLError:
                                if time.monotonic() >= deadline:
                                    raise
                                time.sleep(.05)
                        if phase != 'reopen':
                            # The baseline is never replayed: losing pre-restart data cannot
                            # be masked by writing the newest sample again.
                            baseline = (oldest - 10_000, 8)
                            points = [baseline, (newest, 12)] if phase == 'initial' else [(oldest, 5), (newest, 12)]
                            body = b''.join(json.dumps({'metric': labels, 'timestamps': [at], 'values': [v]}).encode() + b'\n'
                                            for at, v in points)
                            with opener.open(origin + '/api/v1/import', data=body, timeout=5) as response:
                                self.assertEqual(response.status, 204)
                            with opener.open(origin + '/internal/force_flush', timeout=5) as response:
                                self.assertEqual(response.status, 200)
                            expected = sorted(points if phase == 'initial' else [baseline, *points])
                        selector = urlencode({'match[]': f'tel021_fixture{{run="{labels["run"]}"}}'})
                        with opener.open(origin + '/api/v1/export?' + selector, timeout=5) as response:
                            actual = []
                            for line in response:
                                row = json.loads(line)
                                self.assertEqual(row['metric'], labels)
                                self.assertEqual(len(row['timestamps']), len(row['values']))
                                self.assertTrue(all(type(t) is int for t in row['timestamps']))
                                actual.extend(zip(row['timestamps'], row['values']))
                        self.assertEqual(sorted(actual), expected, phase)
                    finally:
                        proc.terminate()
                        try:
                            proc.wait(timeout=15)
                        except subprocess.TimeoutExpired:
                            proc.kill()
                            proc.wait()
                            raise
                    self.assertEqual(proc.returncode, 0, phase)
