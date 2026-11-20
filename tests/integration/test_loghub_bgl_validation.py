"""Converter boundaries: label leakage, source identity and complete buckets."""
import importlib.util
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
SPEC = importlib.util.spec_from_file_location("loghub_bgl", ROOT / "scripts/validate-loghub-bgl.py")
BGL = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(BGL)


class LoghubBGLValidationTests(unittest.TestCase):
    def test_publisher_label_never_changes_detector_input(self):
        body = b"1117838570 2005.06.03 R02-M1 2005-06-03-15.42.50.363779 R02-M1 RAS KERNEL INFO cache parity error corrected\n"
        normal = BGL.parse_line(b"- " + body)
        alert = BGL.parse_line(b"ALERT_ONLY_LABEL " + body)
        self.assertFalse(normal[1])
        self.assertTrue(alert[1])
        first = BGL.event_from_row((7, normal[0], normal[2]), BGL.ARCHIVE_SHA256)
        second = BGL.event_from_row((7, alert[0], alert[2]), BGL.ARCHIVE_SHA256)
        self.assertEqual(first, second)
        self.assertNotIn(b"ALERT_ONLY_LABEL", BGL.encode(first))
        self.assertEqual(first["hostname"], "R02-M1")
        self.assertEqual(first["application"], "KERNEL")
        self.assertEqual(first["event_category"], "KERNEL")
        self.assertEqual(first["severity"], "info")
        self.assertEqual(first["message"], "cache parity error corrected")
        self.assertEqual(first["timestamp"], first["received_timestamp"])

    def test_identical_lines_keep_distinct_original_identities(self):
        raw = b"- 1117838570 2005.06.03 host date host RAS KERNEL INFO corrected\n"
        timestamp, _, body, _ = BGL.parse_line(raw)
        first = BGL.event_from_row((1, timestamp, body), BGL.ARCHIVE_SHA256)
        second = BGL.event_from_row((2, timestamp, body), BGL.ARCHIVE_SHA256)
        self.assertNotEqual(first["event_id"], second["event_id"])
        self.assertEqual(first["raw_sha256"], second["raw_sha256"])

    def test_published_empty_content_remains_empty(self):
        timestamp, alert, body, parts = BGL.parse_line(b"- 1120866514 2005.07.08 host date host RAS KERNEL FATAL\n")
        self.assertFalse(alert)
        self.assertEqual(parts[8], "")
        self.assertEqual(BGL.event_from_row((1579029, timestamp, body), BGL.ARCHIVE_SHA256)["message"], "")

    def test_untrusted_record_bounds_and_encoding_fail_closed(self):
        for raw in (b"broken\n", b"x" * 65537, b"- 123 date host date host RAS KERNEL INFO no-newline", b"- 123 date host date host RAS KERNEL INFO \xff\n"):
            with self.subTest(raw=raw[:16]):
                with self.assertRaises((ValueError, UnicodeError)):
                    BGL.parse_line(raw)

    def test_shards_keep_order_and_indivisible_buckets(self):
        training = {"from": "2005-06-04T00:00:00Z", "to": "2005-06-05T00:00:00Z", "events": []}
        cases = [{"id": str(i), "label": "normal", "window": {"events": []}} for i in range(257)]
        shards = list(BGL.case_shards(training, cases))
        self.assertEqual([len(shard) for shard in shards], [128, 128, 1])
        self.assertEqual([item for shard in shards for item in shard], cases)
        oversized = {"id": "large", "window": {"events": [None] * 50001}}
        with self.assertRaisesRegex(ValueError, "indivisible"):
            list(BGL.case_shards(training, [oversized]))


if __name__ == "__main__":
    unittest.main()
