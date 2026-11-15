"""Qualification must survive real Go JSON chunking and fail on incomplete data."""
import importlib.util
import json
from pathlib import Path
import unittest

ROOT = Path(__file__).resolve().parents[2]
spec = importlib.util.spec_from_file_location("sentinel_pressure_runner", ROOT / "scripts/run-sentinel-storage-pressure.py")
runner = importlib.util.module_from_spec(spec)
spec.loader.exec_module(runner)


def event(test, output=None, action="output"):
    row = {"Package": "native", "Test": test, "Action": action}
    if output is not None:
        row["Output"] = output
    return json.dumps(row)


class PressureEvidenceTests(unittest.TestCase):
    def test_cpu_evidence_requires_kernel_receipts_coverage_and_restart(self):
        events = [{"test": "TestSentinelCPUUtilizationInstalledNativePostgresVMRestart", "action": "pass"}]
        e = dict(actual_native_process=True, actual_kernel_aggregate_and_cores=True,
                 actual_mtls=True, actual_nonowner_postgresql=True, cpu_basis_consistent=True,
                 exact_originals_and_receipts=True, restart_baseline_omitted=True, writer_reaped=True,
                 actual_vm_cpu_visible=33, admitted_originals=3, original_sha256={str(i): "a"*64 for i in range(3)},
                 fresh_receipts=3, lost_reply_attempts=2, outage_requests=1, restart_exit=0,
                 native_failure_signal="SIGKILL", crash_boundary="settled_publication",
                 freeze_attempts=1, frozen_next_sequence=4)
        self.assertTrue(runner.cpu_passed(0, events, [e], []))
        for k, v in e.items():
            with self.subTest(field=k):
                bad=dict(e);bad.pop(k)
                self.assertFalse(runner.cpu_passed(0, events, [bad], []))
        self.assertFalse(runner.cpu_passed(143, events, [e], []))
        self.assertFalse(runner.cpu_passed(0, [{**events[0], "action": "skip"}], [e], []))
        self.assertFalse(runner.cpu_passed(0, events, [e, e], []))
        self.assertFalse(runner.cpu_passed(0, events, [e], ["truncated evidence"]))

    def test_family_qualification_requires_all_kernel_store_and_cleanup_evidence(self):
        root = "TestSentinelFamiliesKernelPressureInstalled"
        evidence = []
        for family in ["logs", "software", "file_integrity"]:
            for mode in ["bytes", "inodes"]:
                field = {"logs": "admission_blocks_lower_bound", "software": "rejected_software_snapshots_lower_bound",
                         "file_integrity": "rejected_file_integrity_snapshots_lower_bound"}[family]
                a = dict(uncertain=True, unclean_restarts="1", **{field: "2" if mode == "bytes" else "0"})
                evidence.append(dict(family=family, mode=mode, actual_native_process=True, actual_mtls=True,
                    actual_nonowner_postgresql=True, actual_kernel_enospc=True,
                    original_checkpoint_preserved=True, exact_central_originals_and_receipts=True,
                    fresh_collection_and_ack_progress=True, writer_reaped=True, container_cleanup_complete=True,
                    restart_exit=0, native_failure_exit=137 if mode == "bytes" else 1,
                    admitted_originals=3, original_sha256={str(i): "a" * 64 for i in range(3)},
                    outage_requests=2, lost_reply_attempts=2, actual_victorialogs_visible=family == "logs",
                    kernel_free_blocks=0 if mode == "bytes" else 100,
                    kernel_free_inodes=0 if mode == "inodes" else 100,
                    **{"log_accounting" if family == "logs" else "typed_accounting": a}))
        events = [{"test": root + "/" + e["family"] + "_" + e["mode"], "action": "pass"} for e in evidence]
        events.append({"test": root, "action": "pass"})
        self.assertTrue(runner.families_passed(0, events, evidence, []))
        for field in ["actual_mtls", "actual_kernel_enospc", "exact_central_originals_and_receipts",
                      "container_cleanup_complete", "actual_victorialogs_visible", "writer_reaped"]:
            with self.subTest(field=field):
                self.assertFalse(runner.families_passed(0, events, [dict(evidence[0], **{field: False})] + evidence[1:], []))
        for bad in [evidence[:-1], evidence + evidence[:1], [dict(evidence[0], kernel_free_blocks=1)] + evidence[1:],
                    [dict(evidence[0], log_accounting={})] + evidence[1:]]:
            self.assertFalse(runner.families_passed(0, events, bad, []))
        self.assertFalse(runner.families_passed(143, events, evidence, []))
        self.assertFalse(runner.families_passed(0, events, evidence, ["truncated evidence"]))
        self.assertFalse(runner.families_passed(0, [dict(events[0], action="skip")] + events[1:], evidence, []))

    def test_replay_requires_complete_real_workload_and_resource_evidence(self):
        root = "TestSentinelExtendedReplayInstalled"
        events = [{"test": name, "action": "pass"} for name in [root, root+"/recovered", root+"/blocked"]]
        evidence = [dict(mode=mode, backlog_samples=32, actual_native_process=True,
                         actual_pg_receipts=True, actual_vm_query_visible=True,
                         fresh_before_history_complete=True, exact_originals_preserved=True,
                         writer_reaped=True, rss_peak_bytes=64 << 20)
                    for mode in ["recovered", "blocked"]]
        self.assertTrue(runner.replay_passed(0, events, evidence, []))
        for field, value in [("backlog_samples", 3), ("actual_pg_receipts", False),
                             ("actual_vm_query_visible", False), ("fresh_before_history_complete", False),
                             ("exact_originals_preserved", False), ("writer_reaped", False),
                             ("rss_peak_bytes", 0), ("rss_peak_bytes", 129 << 20)]:
            with self.subTest(field=field):
                bad = [dict(evidence[0], **{field: value}), evidence[1]]
                self.assertFalse(runner.replay_passed(0, events, bad, []))
        self.assertFalse(runner.replay_passed(0, events, evidence+evidence[:1], []))
        self.assertFalse(runner.replay_passed(0, events[:-1], evidence, []))
        self.assertFalse(runner.replay_passed(143, events, evidence, []))

    def test_replay_marker_uses_existing_chunk_and_truncation_guards(self):
        text = "SENTINEL_REPLAY_EVIDENCE " + json.dumps({"mode": "blocked"}) + "\n"
        _, evidence, errors = runner.parse_installed_events(event("case", text[:25])+"\n"+event("case", text[25:]), "SENTINEL_REPLAY_EVIDENCE ")
        self.assertEqual(evidence, [{"mode": "blocked"}])
        self.assertFalse(errors)
        _, _, errors = runner.parse_installed_events(event("case", text[:-1]), "SENTINEL_REPLAY_EVIDENCE ")
        self.assertTrue(errors)

    def test_long_interleaved_go_output_preserves_both_complete_records(self):
        root = "TestSentinelStoragePressureInstalled"
        records = {mode: "    source.go:42: SENTINEL_PRESSURE_EVIDENCE " + json.dumps({"mode": mode, "queue_file_sha256": {str(i): "a" * 64 for i in range(20)}}) + "\n" for mode in ["bytes", "inodes"]}
        chunks = []
        for offset in range(0, max(map(len, records.values())), 1024):
            for mode, text in records.items():
                if offset < len(text):
                    chunks.append(event(root + "/" + mode, text[offset:offset+1024]))
        chunks += [event(name, action="pass") for name in [root, root+"/bytes", root+"/inodes"]]
        events, evidence, errors = runner.parse_installed_events("\n".join(chunks))
        self.assertTrue(runner.installed_passed(0, events, evidence, errors))
        self.assertEqual([len(e["queue_file_sha256"]) for e in evidence], [20, 20])
        self.assertFalse(runner.installed_passed(143, events, evidence, errors))

    def test_truncation_malformed_and_duplicate_evidence_cannot_qualify(self):
        for text in ['SENTINEL_PRESSURE_EVIDENCE {"mode":"bytes"', 'SENTINEL_PRESSURE_EVIDENCE {broken}\n']:
            with self.subTest(text=text):
                events, evidence, errors = runner.parse_installed_events(event("case", text))
                self.assertTrue(errors)
                self.assertFalse(runner.installed_passed(0, events, evidence, errors))
        root = "TestSentinelStoragePressureInstalled"
        events = [{"test": name, "action": "pass"} for name in [root, root+"/bytes", root+"/inodes"]]
        evidence = [{"mode": "bytes"}, {"mode": "inodes"}]
        self.assertFalse(runner.installed_passed(0, events, evidence + evidence[:1], []))
        self.assertFalse(runner.installed_passed(0, events[:-1] + [{"test": root+"/inodes", "action": "skip"}], evidence, []))


if __name__ == "__main__":
    unittest.main()
