export type ChartPoint = {
  tsMs: number;
  label: string;
  value: number;
};

export type TelemetrySeries = {
  id: string;
  label: string;
  segments: ChartPoint[][];
  min: number;
  max: number;
  latest: number | null;
  pointCount: number;
  gapCount: number;
};

export type TimelineBucket = {
  timestamp: string;
  tsMs: number;
  total: number;
  severities: Record<string, number>;
};

export type RankBar = {
  key: string;
  value: number;
  displayValue: string;
  secondary?: string;
  sharePct: number;
};

function formatShortTime(tsMs: number): string {
  const d = new Date(tsMs);
  if (!Number.isFinite(d.getTime())) return String(tsMs);
  return d.toISOString().slice(11, 19) + "Z";
}

function seriesNameFromLabels(labels: Record<string, unknown> | undefined, fallback: string): string {
  if (!labels) return fallback;
  const parts: string[] = [];
  if (typeof labels.__name__ === "string" && labels.__name__) parts.push(labels.__name__);
  const extras = Object.entries(labels)
    .filter(([k, v]) => k !== "__name__" && k !== "workspace_id" && typeof v === "string" && v)
    .slice(0, 3)
    .map(([k, v]) => `${k}=${v}`);
  return extras.length ? `${parts[0] || fallback} (${extras.join(", ")})` : (parts[0] || fallback);
}

function segmentSeriesPoints(rawPoints: ChartPoint[]): { segments: ChartPoint[][]; gapCount: number } {
  if (!rawPoints.length) return { segments: [], gapCount: 0 };
  const sorted = [...rawPoints].sort((a, b) => a.tsMs - b.tsMs);
  if (sorted.length < 2) return { segments: [sorted], gapCount: 0 };
  const deltas: number[] = [];
  for (let i = 1; i < sorted.length; i++) {
    const dt = sorted[i].tsMs - sorted[i - 1].tsMs;
    if (dt > 0) deltas.push(dt);
  }
  deltas.sort((a, b) => a - b);
  const medianDelta = deltas.length ? deltas[Math.floor(deltas.length / 2)] : 0;
  const gapThreshold = medianDelta > 0 ? medianDelta * 2.5 : Number.POSITIVE_INFINITY;

  const segments: ChartPoint[][] = [[sorted[0]]];
  let gapCount = 0;
  for (let i = 1; i < sorted.length; i++) {
    const prev = sorted[i - 1];
    const curr = sorted[i];
    if (curr.tsMs - prev.tsMs > gapThreshold) {
      gapCount++;
      segments.push([curr]);
    } else {
      segments[segments.length - 1].push(curr);
    }
  }
  return { segments, gapCount };
}

function finiteNumber(value: unknown): number | null {
  if (typeof value !== "number" && typeof value !== "string") return null;
  if (typeof value === "string" && (!value.trim() || value.trim() !== value)) return null;
  const number = Number(value);
  return Number.isFinite(number) ? number : null;
}

function parseRawPoints(values: unknown): ChartPoint[] {
  if (!Array.isArray(values)) return [];
  const points: ChartPoint[] = [];
  for (const item of values) {
    if (Array.isArray(item) && item.length >= 2) {
      const rawTs = finiteNumber(item[0]);
      const rawVal = finiteNumber(item[1]);
      if (rawTs === null || rawVal === null) continue;
      // Heuristic: Prometheus uses epoch seconds (~1.7e9); JS uses ms (~1.7e12).
      const tsMs = rawTs > 1e11 ? rawTs : rawTs * 1000;
      points.push({ tsMs, label: formatShortTime(tsMs), value: rawVal });
    } else if (item && typeof item === "object") {
      const rec = item as Record<string, unknown>;
      const rawVal = finiteNumber(rec.value);
      const rawTs = typeof rec.timestamp === "string"
        ? Date.parse(rec.timestamp)
        : typeof rec.ts === "number"
          ? (rec.ts > 1e11 ? rec.ts : rec.ts * 1000)
          : Number.NaN;
      if (Number.isFinite(rawTs) && rawVal !== null) {
        points.push({ tsMs: rawTs, label: formatShortTime(rawTs), value: rawVal });
      }
    }
  }
  return points;
}

/**
 * Extracts validated telemetry series without interpolating or zeroing missing gaps.
 * Accepts the collector API's `{ series: { status, data } }`, a matrix,
 * `{ series: [...] }`, or `{ values: [...] }`.
 */
export function extractTelemetrySeries(payload: unknown): TelemetrySeries[] {
  if (!payload || typeof payload !== "object") return [];
  const root = payload as Record<string, unknown>;
  if (root.series && typeof root.series === "object" && !Array.isArray(root.series)) {
    const matrix = root.series as Record<string, unknown>;
    const data = matrix.data as Record<string, unknown> | undefined;
    if (matrix.status !== "success" || !data || data.resultType !== "matrix" || !Array.isArray(data.result)) return [];
    return extractTelemetrySeries(matrix);
  }
  const data = root.data && typeof root.data === "object" ? (root.data as Record<string, unknown>) : null;
  const rawList: Array<{ label: string; values: unknown }> = [];

  if (data && Array.isArray(data.result)) {
    data.result.forEach((entry, idx) => {
      if (!entry || typeof entry !== "object") return;
      const obj = entry as Record<string, unknown>;
      rawList.push({
        label: seriesNameFromLabels(obj.metric as Record<string, unknown> | undefined, `Series ${idx + 1}`),
        values: obj.values,
      });
    });
  } else if (Array.isArray(root.series)) {
    root.series.forEach((entry, idx) => {
      if (!entry || typeof entry !== "object") return;
      const obj = entry as Record<string, unknown>;
      rawList.push({
        label: typeof obj.name === "string" && obj.name
          ? obj.name
          : seriesNameFromLabels(obj.metric as Record<string, unknown> | undefined, `Series ${idx + 1}`),
        values: obj.values ?? obj.points,
      });
    });
  } else if (Array.isArray(root.values)) {
    rawList.push({ label: String(root.metric || "Metric"), values: root.values });
  }

  const out: TelemetrySeries[] = [];
  rawList.forEach((entry, idx) => {
    const pts = parseRawPoints(entry.values);
    if (!pts.length) return;
    const { segments, gapCount } = segmentSeriesPoints(pts);
    const values = pts.map((p) => p.value);
    out.push({
      id: `s-${idx}-${entry.label}`,
      label: entry.label,
      segments,
      min: Math.min(...values),
      max: Math.max(...values),
      latest: pts[pts.length - 1]?.value ?? null,
      pointCount: pts.length,
      gapCount,
    });
  });
  return out;
}

/**
 * Normalizes log analytics timeline + severity buckets into chronological chart bars.
 */
export function normalizeTimelineBuckets(analyticsPayload: unknown): TimelineBucket[] {
  if (!analyticsPayload || typeof analyticsPayload !== "object") return [];
  const root = analyticsPayload as Record<string, unknown>;
  const byTs = new Map<string, TimelineBucket>();
  const explicitTotals = new Set<string>();

  const timeline = Array.isArray(root.timeline)
    ? root.timeline
    : Array.isArray(root.buckets)
      ? root.buckets
      : [];
  for (const row of timeline) {
    if (!row || typeof row !== "object") continue;
    const rec = row as Record<string, unknown>;
    const ts = String(rec.timestamp || rec.ts || "");
    const tsMs = Date.parse(ts);
    const count = finiteNumber(rec.count === undefined ? rec.total : rec.count);
    if (!ts || !Number.isFinite(tsMs) || count === null || count < 0) continue;
    byTs.set(ts, { timestamp: ts, tsMs, total: count, severities: {} });
    explicitTotals.add(ts);
  }

  const sevTimeline = Array.isArray(root.severity_timeline) ? root.severity_timeline : [];
  for (const row of sevTimeline) {
    if (!row || typeof row !== "object") continue;
    const rec = row as Record<string, unknown>;
    const ts = String(rec.timestamp || "");
    const tsMs = Date.parse(ts);
    const sev = String(rec.severity || "unknown").toLowerCase() || "unknown";
    const count = finiteNumber(rec.count);
    if (!ts || !Number.isFinite(tsMs) || count === null || count < 0) continue;
    let bucket = byTs.get(ts);
    if (!bucket) {
      bucket = { timestamp: ts, tsMs, total: 0, severities: {} };
      byTs.set(ts, bucket);
    }
    bucket.severities[sev] = (bucket.severities[sev] || 0) + count;
  }

  for (const [timestamp, bucket] of byTs) {
    if (!explicitTotals.has(timestamp)) bucket.total = Object.values(bucket.severities).reduce((a, b) => a + b, 0);
  }
  return [...byTs.values()].sort((a, b) => a.tsMs - b.tsMs);
}

/**
 * Converts log analytics counts or flow top_talkers into normalized horizontal bars.
 */
export function normalizeRankBars(
  rows: unknown,
  valueField: "count" | "bytes" = "count",
): RankBar[] {
  if (!Array.isArray(rows)) return [];
  const parsed: Array<{ key: string; value: number; displayValue: string; secondary?: string }> = [];
  for (const row of rows) {
    if (!row || typeof row !== "object") continue;
    const rec = row as Record<string, unknown>;
    const key = String(rec.key ?? rec.value ?? rec.name ?? "Unknown");
    const rawVal = Number(rec[valueField] ?? rec.count ?? rec.bytes ?? 0);
    if (!Number.isFinite(rawVal) || rawVal < 0) continue;
    parsed.push({
      key,
      value: rawVal,
      displayValue: valueField === "bytes" ? formatCompactBytes(rawVal) : rawVal.toLocaleString(),
      secondary: typeof rec.records === "number" ? `${rec.records.toLocaleString()} records` : undefined,
    });
  }
  const maxVal = Math.max(1, ...parsed.map((item) => item.value));
  return parsed.slice(0, 12).map((item) => ({
    ...item,
    sharePct: Math.max(0, Math.min(100, (item.value / maxVal) * 100)),
  }));
}

export function formatCompactBytes(value: unknown): string {
  const n = Number(value);
  if (!Number.isFinite(n) || n < 0) return "Unknown";
  if (n < 1024) return `${n.toFixed(0)} B`;
  const units = ["KiB", "MiB", "GiB", "TiB"];
  let scaled = n;
  let u = -1;
  while (scaled >= 1024 && u < units.length - 1) {
    scaled /= 1024;
    u++;
  }
  return `${scaled.toFixed(scaled >= 100 ? 0 : 1)} ${units[u]}`;
}

export function formatDurationSeconds(seconds: unknown): string {
  if (seconds === null || seconds === undefined) return "Not measured";
  const s = Number(seconds);
  if (!Number.isFinite(s) || s < 0) return "Unknown";
  if (s < 60) return `${s.toFixed(s % 1 === 0 ? 0 : 1)}s`;
  if (s < 3600) return `${(s / 60).toFixed(1)}m`;
  if (s < 86400) return `${(s / 3600).toFixed(1)}h`;
  return `${(s / 86400).toFixed(1)}d`;
}
