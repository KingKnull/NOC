import assert from "node:assert/strict";
import test from "node:test";
import {
  extractTelemetrySeries,
  formatCompactBytes,
  formatDurationSeconds,
  normalizeRankBars,
  normalizeTimelineBuckets,
} from "../src-svelte/charts.ts";

test("extractTelemetrySeries parses Prometheus matrix and splits irregular gaps without zero-filling", () => {
  const base = 1764700000;
  const payload = {
    status: "success",
    data: {
      resultType: "matrix",
      result: [
        {
          metric: { __name__: "cpu_usage_idle", host: "core-r1" },
          values: [
            [base, "82.5"],
            [base + 60, "80.0"],
            [base + 120, "78.5"],
            // 10-minute missing gap (> 2.5 * 60s median delta)
            [base + 720, "65.0"],
            [base + 780, "67.2"],
          ],
        },
      ],
    },
  };
  const series = extractTelemetrySeries(payload);
  assert.equal(series.length, 1);
  assert.equal(series[0].label, "cpu_usage_idle (host=core-r1)");
  assert.equal(series[0].segments.length, 2);
  assert.equal(series[0].segments[0].length, 3);
  assert.equal(series[0].segments[1].length, 2);
  assert.equal(series[0].gapCount, 1);
  assert.equal(series[0].min, 65.0);
  assert.equal(series[0].max, 82.5);
  assert.equal(series[0].latest, 67.2);
});

test("extractTelemetrySeries skips non-finite values and supports wrapped series lists", () => {
  const series = extractTelemetrySeries({
    series: [
      {
        name: "if_octets_in",
        points: [
          { timestamp: "2026-12-02T10:00:00Z", value: 100 },
          { timestamp: "2026-12-02T10:01:00Z", value: "NaN" },
          { timestamp: "2026-12-02T10:02:00Z", value: 250 },
        ],
      },
    ],
  });
  assert.equal(series.length, 1);
  assert.equal(series[0].pointCount, 2);
  assert.equal(series[0].min, 100);
  assert.equal(series[0].max, 250);
});

test("normalizeTimelineBuckets merges total and per-severity counts chronologically", () => {
  const buckets = normalizeTimelineBuckets({
    timeline: [
      { timestamp: "2026-12-02T11:00:00Z", count: 14 },
      { timestamp: "2026-12-02T10:00:00Z", count: 8 },
    ],
    severity_timeline: [
      { timestamp: "2026-12-02T10:00:00Z", severity: "critical", count: 3 },
      { timestamp: "2026-12-02T10:00:00Z", severity: "warning", count: 5 },
      { timestamp: "2026-12-02T11:00:00Z", severity: "info", count: 14 },
    ],
  });
  assert.equal(buckets.length, 2);
  assert.equal(buckets[0].timestamp, "2026-12-02T10:00:00Z");
  assert.equal(buckets[0].severities.critical, 3);
  assert.equal(buckets[1].total, 14);
});

test("normalizeRankBars and compact formatters handle edge inputs accurately", () => {
  const bars = normalizeRankBars(
    [
      { key: "10.0.0.1:443", bytes: "2048", records: 5 },
      { key: "10.0.0.2:80", bytes: "1024", records: 2 },
    ],
    "bytes",
  );
  assert.equal(bars[0].sharePct, 100);
  assert.equal(bars[1].sharePct, 50);
  assert.equal(bars[0].displayValue, "2.0 KiB");
  assert.equal(formatCompactBytes(undefined), "Unknown");
  assert.equal(formatDurationSeconds(null), "Not measured");
  assert.equal(formatDurationSeconds(3600), "1.0h");
});

test("collector telemetry uses the actual backend envelope and preserves true zero", () => {
  const envelope = { connector_id: "collector-a", as_of: "2026-12-02T10:01:00Z", series: {
    status: "success", data: { resultType: "matrix", result: [{
      metric: { __name__: "telegraf_cpu_usage_idle", connector_id: "collector-a" },
      values: [[1796205600, "91.5"], [1796205660, "0"]],
    }] },
  } };
  const rows = extractTelemetrySeries(envelope);
  assert.equal(rows.length, 1);
  assert.equal(rows[0].pointCount, 2);
  assert.equal(rows[0].latest, 0);
  assert.equal(rows[0].max, 91.5);
  assert.deepEqual(extractTelemetrySeries({ ...envelope, series: { status: "success", data: { resultType: "matrix", result: [] } } }), []);
});

test("missing, blank and boolean samples never become measured zero", () => {
  const rows = extractTelemetrySeries({ values: [
    [1796205600, null], [1796205660, ""], [1796205720, "  "], [1796205780, false],
    [1796205840, true], [null, "4"], [false, "5"], [1796205900, "0"],
  ] });
  assert.equal(rows.length, 1);
  assert.equal(rows[0].pointCount, 1);
  assert.equal(rows[0].latest, 0);
  assert.equal(rows[0].min, 0);
});

test("severity-only totals sum every category while explicit totals retain authority", () => {
  const timeline = [{ timestamp: "2026-12-02T10:00:00Z", severity: "critical", count: 3 },
    { timestamp: "2026-12-02T10:00:00Z", severity: "warning", count: 5 }];
  assert.equal(normalizeTimelineBuckets({ severity_timeline: timeline })[0].total, 8);
  assert.equal(normalizeTimelineBuckets({ severity_timeline: [...timeline].reverse() })[0].total, 8);
  assert.equal(normalizeTimelineBuckets({ timeline: [{ timestamp: timeline[0].timestamp, count: 0 }], severity_timeline: timeline })[0].total, 0);
  assert.deepEqual(normalizeTimelineBuckets({ timeline: [{ timestamp: timeline[0].timestamp, count: null }], severity_timeline: [] }), []);
});
