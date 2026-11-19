import {
  axisTimestamp,
  formatMetricDisplay,
  isoToUtcDateTimeLocal,
  metricNumber,
  utcDateTimeLocalToIso,
} from "./operationalFormatting";
import { useEffect, useId, useRef, useState } from "react";
import { dateLabel, request, type Entity } from "./api";
import { collectorResponseCurrent, type SampleFreshness } from "./collectorEvidence";
import { sentinelSnapshotCurrent, type SentinelAgent } from "./sentinelEvidence";

export type Definition = { template: string; asset_id: string; definition_hash: string; revision: number };
export type Series = { metric: Record<string, string>; values: [number, string][] };
export type Reading = {
  connector_id: string;
  asset_id: string;
  definition_hash: string;
  revision: number;
  as_of: string;
  sample_freshness: SampleFreshness;
  heartbeat_status: string;
  series: { status: string; data: { resultType: string; result: Series[] } };
  query: { metric: string; start: string; end: string; step_seconds: number; max_points_per_series: number; max_series: number };
  unit: string;
  unit_status: string;
};
export type Query = { metric: string; window: string; start: string; end: string };

type ChartPoint = { at: number; value: number; text: string };

const defaults: Record<string, string> = {
  host_linux: "telegraf_cpu_usage_idle",
  snmp_v3: "telegraf_snmp_uptime_ticks",
  vsphere: "telegraf_vsphere_vm_cpu_usage_average",
  probe_http: "telegraf_http_response_response_time",
  probe_tcp: "telegraf_net_response_response_time",
  probe_service: "telegraf_http_response_response_time",
};

const suggestions = [
  "telegraf_cpu_usage_idle",
  "telegraf_cpu_usage_user",
  "telegraf_mem_used_percent",
  "telegraf_disk_used_percent",
  "telegraf_net_bytes_recv",
  "telegraf_net_bytes_sent",
  "telegraf_snmp_uptime_ticks",
  "telegraf_http_response_response_time",
  "telegraf_net_response_response_time",
  "telegraf_dns_query_query_time_ms",
  "telegraf_x509_cert_expiry",
];

const label = (series: Series) =>
  Object.entries(series.metric)
    .filter(([key]) => !["__name__", "workspace_id", "connector_id", "asset_id"].includes(key))
    .map(([key, value]) => `${key}: ${value}`)
    .join(" · ") || "Default series";

function isCounterCandidate(metricName: string, unit: string): boolean {
  return (
    unit === "bytes" ||
    unit === "count" ||
    unit === "ticks" ||
    /_(total|count|bytes|packets|recv|sent|errors|drops|ticks)$/.test(metricName)
  );
}

// Derives per-second rate between adjacent monotonic counter evaluations.
// Negative deltas (counter resets) and wide gaps are excluded rather than fabricated.
export function deriveCounterRate(
  values: [number, string][],
  maxGapSeconds: number,
): { points: ChartPoint[]; resets: number } {
  const points: ChartPoint[] = [];
  let resets = 0;
  for (let i = 1; i < values.length; i += 1) {
    const [prevAt, prevRaw] = values[i - 1];
    const [at, raw] = values[i];
    const dt = at - prevAt;
    const prev = Number(prevRaw);
    const curr = Number(raw);
    if (!Number.isFinite(dt) || dt <= 0 || dt > maxGapSeconds || !Number.isFinite(prev) || !Number.isFinite(curr)) {
      continue;
    }
    const delta = curr - prev;
    if (delta < 0) {
      resets += 1;
      continue;
    }
    const rate = delta / dt;
    if (Number.isFinite(rate)) {
      points.push({ at, value: rate, text: rate.toPrecision(6) });
    }
  }
  return { points, resets };
}

export function computeSeriesStats(samples: ChartPoint[]): {
  min: number;
  max: number;
  mean: number;
  latest: number;
} | null {
  if (!samples.length) return null;
  let min = Infinity;
  let max = -Infinity;
  const scale = Math.max(1, ...samples.map((s) => Math.abs(s.value)));
  let scaledSum = 0;
  for (const s of samples) {
    if (s.value < min) min = s.value;
    if (s.value > max) max = s.value;
    scaledSum += s.value / scale;
  }
  return {
    min,
    max,
    mean: (scaledSum / samples.length) * scale,
    latest: samples[samples.length - 1].value,
  };
}

export function verifyReading(
  value: Reading,
  connector: Entity,
  definition: Definition,
  query: Query,
  workspace: string,
): boolean {
  if (
    !collectorResponseCurrent(value, connector, definition) ||
    value.series?.status !== "success" ||
    value.series?.data?.resultType !== "matrix" ||
    !Array.isArray(value.series.data.result) ||
    value.query?.metric !== query.metric ||
    value.query.max_points_per_series !== 61 ||
    value.query.max_series !== 256 ||
    !Number.isInteger(value.query.step_seconds) ||
    value.query.step_seconds < 5 ||
    value.query.step_seconds > 1440 ||
    typeof value.unit !== "string" ||
    !["template_field_contract", "unverified"].includes(value.unit_status)
  ) {
    return false;
  }
  const start = Date.parse(value.query.start) / 1000;
  const end = Date.parse(value.query.end) / 1000;
  if (
    !Number.isFinite(start) ||
    !Number.isFinite(end) ||
    end <= start ||
    end - start > 86400.001 ||
    end > Date.parse(value.as_of) / 1000 + 0.001 ||
    value.series.data.result.length > 256
  ) {
    return false;
  }
  if (query.window === "custom") {
    if (Math.abs(start - Date.parse(query.start) / 1000) > 0.001 || Math.abs(end - Date.parse(query.end) / 1000) > 0.001) {
      return false;
    }
  } else if (
    Math.abs(end - start - ({ "15m": 900, "1h": 3600, "6h": 21600, "24h": 86400 }[query.window] || 0)) > 0.001 ||
    Math.abs(end - Date.parse(value.as_of) / 1000) > 0.001
  ) {
    return false;
  }
  const identities = new Set<string>();
  for (const series of value.series.data.result) {
    if (
      !series ||
      typeof series.metric !== "object" ||
      series.metric === null ||
      series.metric.__name__ !== query.metric ||
      series.metric.workspace_id !== workspace ||
      series.metric.connector_id !== connector.id ||
      series.metric.asset_id !== definition.asset_id ||
      series.metric.site !== (connector.site || "") ||
      Object.values(series.metric).some((v) => typeof v !== "string") ||
      !Array.isArray(series.values) ||
      !series.values.length ||
      series.values.length > 61
    ) {
      return false;
    }
    const identity = JSON.stringify(Object.entries(series.metric).sort());
    if (identities.has(identity)) return false;
    identities.add(identity);
    let previous = -Infinity;
    for (const point of series.values) {
      if (
        !Array.isArray(point) ||
        point.length !== 2 ||
        typeof point[0] !== "number" ||
        !Number.isFinite(point[0]) ||
        point[0] <= previous ||
        point[0] < start - 0.001 ||
        point[0] > end + 0.001 ||
        typeof point[1] !== "string" ||
        !point[1].trim() ||
        !Number.isFinite(Number(point[1]))
      ) {
        return false;
      }
      previous = point[0];
    }
  }
  return true;
}

function buildPolylineSegments(
  samples: ChartPoint[],
  stepSeconds: number,
  x: (at: number) => number,
  y: (val: number) => number,
): string[][] {
  const lines: string[][] = [[]];
  samples.forEach((sample, index) => {
    if (index && sample.at - samples[index - 1].at > stepSeconds * 1.5) lines.push([]);
    lines.at(-1)!.push(`${x(sample.at)},${y(sample.value)}`);
  });
  return lines.filter((line) => line.length > 1);
}

function axisTickLabel(val: number, unit: string): string {
  if (unit === "bytes" || unit === "bytes_per_second") {
    return formatMetricDisplay(val, unit);
  }
  return metricNumber(val, unit);
}

function MetricChart({
  series,
  overlays,
  reading,
  rateMode,
}: {
  series: Series;
  overlays: Series[];
  reading: Reading;
  rateMode: boolean;
}) {
  const title = useId();
  const rawSamples: ChartPoint[] = series.values.map(([at, text]) => ({ at, value: Number(text), text }));
  const maxGap = reading.query.step_seconds * 1.5;
  const derived = rateMode ? deriveCounterRate(series.values, maxGap) : null;
  const samples = rateMode ? derived!.points : rawSamples;
  const displayUnit = rateMode
    ? reading.unit === "bytes"
      ? "bytes_per_second"
      : "per_second"
    : reading.unit;

  const overlayPoints = overlays.slice(0, 4).map((item, idx) => ({
    label: label(item),
    colorClass: `metric-series-${(idx + 1) % 5}`,
    samples: rateMode
      ? deriveCounterRate(item.values, maxGap).points
      : item.values.map(([at, text]) => ({ at, value: Number(text), text })),
  }));

  const [point, setPoint] = useState(() => Math.max(0, samples.length - 1));
  const stats = computeSeriesStats(samples);

  if (!samples.length) {
    return (
      <div className="metric-empty" role="status">
        <strong>Insufficient adjacent samples to compute a positive per-second rate.</strong>
        <p>
          {derived?.resets
            ? `${derived.resets} counter reset interval(s) were skipped.`
            : "At least two contiguous evaluation steps are required."}{" "}
          Disable rate mode to inspect raw counter samples.
        </p>
      </div>
    );
  }

  const start = Date.parse(reading.query.start) / 1000;
  const end = Date.parse(reading.query.end) / 1000;
  const allValues = [
    ...samples.map((p) => p.value),
    ...overlayPoints.flatMap((o) => o.samples.map((p) => p.value)),
  ];
  const low = Math.min(...allValues);
  const high = Math.max(...allValues);
  // Divide before subtracting so two finite opposite-extreme values never overflow.
  const scale = Math.max(Math.abs(low), Math.abs(high), 1);
  const lo = low / scale;
  const hi = high / scale;
  const x = (at: number) => 92 + ((at - start) * 658) / (end - start);
  const y = (value: number) => (hi === lo ? 130 : 214 - ((value / scale - lo) * 170) / (hi - lo));
  const primaryLines = buildPolylineSegments(samples, reading.query.step_seconds, x, y);
  const gaps = Math.max(0, Math.floor((end - start) / reading.query.step_seconds) + 1 - rawSamples.length);
  const safeIndex = Math.min(point, samples.length - 1);
  const focused = samples[safeIndex];

  return (
    <div className="metric-chart">
      {stats ? (
        <dl className="metric-stats" aria-label="Series summary statistics">
          <div>
            <dt>Latest</dt>
            <dd>
              <bdi className="technical-value" dir="ltr">{formatMetricDisplay(stats.latest, displayUnit)}</bdi>
            </dd>
          </div>
          <div>
            <dt>Minimum</dt>
            <dd>
              <bdi className="technical-value" dir="ltr">{formatMetricDisplay(stats.min, displayUnit)}</bdi>
            </dd>
          </div>
          <div>
            <dt>Mean</dt>
            <dd>
              <bdi className="technical-value" dir="ltr">{formatMetricDisplay(stats.mean, displayUnit)}</bdi>
            </dd>
          </div>
          <div>
            <dt>Maximum</dt>
            <dd>
              <bdi className="technical-value" dir="ltr">{formatMetricDisplay(stats.max, displayUnit)}</bdi>
            </dd>
          </div>
          <div>
            <dt>Samples / gaps</dt>
            <dd>
              <bdi className="technical-value" dir="ltr">
                {rawSamples.length} / {gaps}
              </bdi>
            </dd>
          </div>
        </dl>
      ) : null}
      <svg viewBox="0 0 780 264" role="img" aria-labelledby={title}>
        <title id={title}>
          {reading.query.metric} in {displayUnit}; {samples.length} plotted points from{" "}
          {dateLabel(reading.query.start, true)} to {dateLabel(reading.query.end, true)}. {gaps} evaluation slots have
          no returned reading. Use the readings table for exact values.
        </title>
        {[0, 1, 2].map((i) => (
          <g key={i}>
            <line x1="92" x2="750" y1={44 + i * 85} y2={44 + i * 85} className="metric-gridline" />
            <text x="84" y={48 + i * 85} textAnchor="end">
              {low !== high || i === 1
                ? axisTickLabel(i === 0 ? high : i === 2 ? low : low / 2 + high / 2, displayUnit)
                : ""}
            </text>
          </g>
        ))}
        <line x1="92" x2="750" y1="215" y2="215" className="metric-axis" />
        {[start, start + (end - start) / 2, end].map((at, i) => (
          <text key={i} x={x(at)} y="244" textAnchor={i === 0 ? "start" : i === 2 ? "end" : "middle"}>
            {axisTimestamp(new Date(at * 1000).toISOString(), reading.query.start, reading.query.end)}
          </text>
        ))}
        {overlayPoints.map((ov) => (
          <g key={ov.label} className={ov.colorClass}>
            {buildPolylineSegments(ov.samples, reading.query.step_seconds, x, y).map((line, idx) => (
              <polyline key={idx} points={line.join(" ")} className="metric-line is-secondary">
                <title>{ov.label}</title>
              </polyline>
            ))}
          </g>
        ))}
        <g className="metric-series-0">
          {primaryLines.map((line, i) => (
            <polyline key={i} points={line.join(" ")} className="metric-line" />
          ))}
          {samples.map((sample, i) => (
            <g key={sample.at} onPointerEnter={() => setPoint(i)} onClick={() => setPoint(i)}>
              <circle cx={x(sample.at)} cy={y(sample.value)} r={10} className="metric-point-hit">
                <title>
                  {dateLabel(new Date(sample.at * 1000).toISOString(), true)} ·{" "}
                  {formatMetricDisplay(sample.value, displayUnit)} (raw: {sample.text})
                </title>
              </circle>
              <circle cx={x(sample.at)} cy={y(sample.value)} r={i === safeIndex ? 4.5 : 2.25} className="metric-point" />
            </g>
          ))}
        </g>
        <line x1={x(focused.at)} x2={x(focused.at)} y1="32" y2="215" className="metric-crosshair" />
      </svg>
      {overlayPoints.length > 0 ? (
        <div className="histogram-legend" aria-label="Compared series legend">
          <span className="metric-series-0">
            <span className="metric-series-swatch" aria-hidden="true" />
            {label(series)} (primary)
          </span>
          {overlayPoints.map((ov) => (
            <span key={ov.label} className={ov.colorClass}>
              <span className="metric-series-swatch" aria-hidden="true" />
              {ov.label}
            </span>
          ))}
        </div>
      ) : null}
      <div className="metric-readout">
        <label>
          Inspect reading
          <input
            type="range"
            min={0}
            max={samples.length - 1}
            value={safeIndex}
            onChange={(event) => setPoint(Number(event.target.value))}
          />
        </label>
        <output title={`Exact value: ${focused.text} ${displayUnit}`}>
          <bdi className="technical-value" dir="ltr">{formatMetricDisplay(focused.value, displayUnit)}</bdi>
          {displayUnit === "bytes" ? (
            <>
              {" "}
              (<bdi className="technical-value" dir="ltr">{metricNumber(focused.value, "bytes")}</bdi> bytes)
            </>
          ) : null}{" "}
          · <bdi className="technical-value" dir="ltr">{dateLabel(new Date(focused.at * 1000).toISOString(), true)}</bdi>
        </output>
      </div>
      <p className="measurement-copy">
        {rawSamples.length} returned readings · {gaps} slots without a returned reading.
        {rateMode && derived ? ` Derived positive rate/s (${derived.resets} counter reset interval(s) omitted).` : ""}{" "}
        Lines break across missing slots. Store evaluation clocks and resolution do not establish source sampling
        intervals or availability.
      </p>
      <details className="metric-readings">
        <summary>Exact readings ({rawSamples.length})</summary>
        <div
          className="table-scroll metric-table-scroll"
          tabIndex={0}
          role="region"
          aria-label="Exact metric readings · scroll to view all columns"
        >
          <table aria-label="Exact metric readings">
            <thead>
              <tr>
                <th scope="col">Evaluation clock (UTC)</th>
                <th scope="col" className="numeric-value">Raw value</th>
                {reading.unit === "bytes" ? (
                  <th scope="col" className="numeric-value">Scaled</th>
                ) : null}
                <th scope="col">Unit</th>
              </tr>
            </thead>
            <tbody>
              {rawSamples.map((sample) => (
                <tr key={sample.at}>
                  <td>
                    <bdi className="technical-value" dir="ltr">{new Date(sample.at * 1000).toISOString()}</bdi>
                  </td>
                  <td className="numeric-value">
                    <bdi className="technical-value" dir="ltr">{sample.text}</bdi>
                  </td>
                  {reading.unit === "bytes" ? (
                    <td className="numeric-value">
                      <bdi className="technical-value" dir="ltr">{formatMetricDisplay(sample.value, "bytes")}</bdi>
                    </td>
                  ) : null}
                  <td>{reading.unit}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </details>
    </div>
  );
}

export function CollectorMetricExplorer({
  connector,
  base,
  live,
}: {
  connector: Entity;
  base: string;
  live: boolean;
}) {
  const definition = connector.collector_config as Definition;
  const initial: Query = {
    metric: defaults[definition.template] || suggestions[0],
    window: "1h",
    start: isoToUtcDateTimeLocal(new Date(Date.now() - 3_600_000).toISOString()),
    end: isoToUtcDateTimeLocal(new Date().toISOString()),
  };
  const [draft, setDraft] = useState(initial);
  const [query, setQuery] = useState<Query | null>(null);
  const [reading, setReading] = useState<Reading | null>(null);
  const [error, setError] = useState("");
  const [refresh, setRefresh] = useState(0);
  const [interval, setIntervalSeconds] = useState(0);
  const [pending, setPending] = useState(false);
  const [seriesIndex, setSeriesIndex] = useState(0);
  const [compared, setCompared] = useState<number[]>([]);
  const [rateMode, setRateMode] = useState(false);
  const [seriesPage, setSeriesPage] = useState(0);
  const [online, setOnline] = useState(typeof navigator === "undefined" ? true : navigator.onLine);
  const [foreground, setForeground] = useState(
    typeof document === "undefined" ? true : document.visibilityState === "visible",
  );
  const [completed, setCompleted] = useState(0);
  const [clock, setClock] = useState(() => Date.now());
  const datalist = useId();
  const generation = useRef(0);

  useEffect(() => {
    const update = () => {
      setOnline(navigator.onLine);
      setForeground(document.visibilityState === "visible");
    };
    window.addEventListener("online", update);
    window.addEventListener("offline", update);
    document.addEventListener("visibilitychange", update);
    return () => {
      window.removeEventListener("online", update);
      window.removeEventListener("offline", update);
      document.removeEventListener("visibilitychange", update);
    };
  }, []);

  useEffect(() => {
    if (!query || !online || !foreground) return;
    const abort = new AbortController();
    const ticket = ++generation.current;
    setReading(null);
    setPending(true);
    setError("");
    setCompleted(0);
    const params = new URLSearchParams({ metric: query.metric });
    if (query.window === "custom") {
      params.set("start", query.start);
      params.set("end", query.end);
    } else {
      params.set("window", query.window);
    }
    request<Reading>(`${base}/connectors/${connector.id}/telemetry?${params}`, { signal: abort.signal })
      .then((value) => {
        if (abort.signal.aborted || ticket !== generation.current) return;
        if (!verifyReading(value, connector, definition, query, base.split("/").at(-1) || "")) {
          throw new Error(
            "The returned query does not match the current collector and time window. Refresh the collector.",
          );
        }
        setReading(value);
        setSeriesIndex(0);
        setCompared([]);
        setSeriesPage(0);
        setClock(Date.now());
      })
      .catch((cause: Error) => {
        if (!abort.signal.aborted && ticket === generation.current) {
          setReading(null);
          setError(cause.message);
        }
      })
      .finally(() => {
        if (!abort.signal.aborted && ticket === generation.current) {
          setPending(false);
          setCompleted(Date.now());
        }
      });
    return () => {
      abort.abort();
      generation.current += 1;
    };
  }, [query, refresh, base, connector.id, definition.definition_hash, online, foreground]);

  useEffect(() => {
    if (!query || !interval || !completed || !live || !online || !foreground || query.window === "custom") return;
    const timer = setTimeout(() => setRefresh((value) => value + 1), interval * 1000);
    return () => clearTimeout(timer);
  }, [query, interval, completed, live, online, foreground]);

  // 15-second freshness cadence avoids 1 Hz idle React re-renders.
  useEffect(() => {
    if (!reading || !foreground) return;
    const timer = window.setInterval(() => setClock(Date.now()), 15_000);
    return () => clearInterval(timer);
  }, [reading, foreground]);

  const series = reading?.series.data.result || [];
  const expired = !!reading && clock - Date.parse(reading.as_of) > Math.max(interval || 60, 60) * 1000;
  const counterEligible = !!reading && isCounterCandidate(reading.query.metric, reading.unit);

  function submit(event: React.FormEvent) {
    event.preventDefault();
    setError("");
    if (!/^telegraf_[A-Za-z0-9_]{1,131}$/.test(draft.metric)) {
      setError("Supply an exact Telegraf metric name.");
      return;
    }
    const next = { ...draft };
    if (draft.window === "custom") {
      const startIso = utcDateTimeLocalToIso(draft.start);
      const endIso = utcDateTimeLocalToIso(draft.end);
      if (!startIso || !endIso) {
        setError("Supply valid UTC start and end timestamps.");
        return;
      }
      const start = Date.parse(startIso);
      const end = Date.parse(endIso);
      const now = Date.now();
      if (end - start < 300_000 || end - start > 86_400_000 || end > now + 60_000 || start < now - 30 * 86_400_000) {
        setError("Choose a UTC interval of 5 minutes to 24 hours within the past 30 days.");
        return;
      }
      next.start = new Date(start).toISOString();
      next.end = new Date(Math.min(end, now)).toISOString();
    }
    setRateMode(false);
    setQuery(next);
    setRefresh((value) => value + 1);
  }

  function toggleCompare(idx: number) {
    setCompared((prev) =>
      prev.includes(idx) ? prev.filter((item) => item !== idx) : [...prev.filter((item) => item !== seriesIndex), idx].slice(-4),
    );
  }

  const overlaySeries = compared
    .filter((idx) => idx !== seriesIndex && Boolean(series[idx]))
    .map((idx) => series[idx]);

  return (
    <section className="metric-explorer" aria-label="Metric explorer">
      <form className="metric-query" onSubmit={submit}>
        <label>
          Metric
          <input
            data-technical
            dir="ltr"
            list={datalist}
            required
            maxLength={140}
            value={draft.metric}
            onChange={(event) => setDraft({ ...draft, metric: event.target.value })}
          />
          <datalist id={datalist}>
            {suggestions.map((name) => (
              <option key={name} value={name} />
            ))}
          </datalist>
        </label>
        <label>
          Time window
          <select value={draft.window} onChange={(event) => setDraft({ ...draft, window: event.target.value })}>
            <option value="15m">Last 15 minutes</option>
            <option value="1h">Last hour</option>
            <option value="6h">Last 6 hours</option>
            <option value="24h">Last 24 hours</option>
            <option value="custom">Historical interval (UTC)</option>
          </select>
        </label>
        <label>
          Refresh
          <select
            value={interval}
            disabled={!live || draft.window === "custom"}
            onChange={(event) => setIntervalSeconds(Number(event.target.value))}
          >
            <option value={0}>Manual</option>
            <option value={30}>Every 30 seconds</option>
            <option value={60}>Every minute</option>
            <option value={300}>Every 5 minutes</option>
          </select>
        </label>
        <button className="button primary" disabled={pending || !online || !foreground}>
          {pending ? "Reading…" : "Run query"}
        </button>
        {draft.window === "custom" && (
          <div className="metric-range">
            <label>
              Start (UTC)
              <input
                type="datetime-local"
                required
                value={isoToUtcDateTimeLocal(draft.start) || draft.start}
                onChange={(event) => setDraft({ ...draft, start: event.target.value })}
              />
            </label>
            <label>
              End (UTC)
              <input
                type="datetime-local"
                required
                value={isoToUtcDateTimeLocal(draft.end) || draft.end}
                onChange={(event) => setDraft({ ...draft, end: event.target.value })}
              />
            </label>
          </div>
        )}
      </form>
      {error && (
        <p className="error-banner" role="alert">
          {error}
        </p>
      )}
      {(!online || !foreground) && (
        <p className="warning-banner" role="status">
          Queries paused while {online ? "this console is in the background" : "the browser is offline"}. Displayed
          readings are retained snapshots.
        </p>
      )}
      {!query && (
        <div className="metric-empty">
          <strong>Read the signal over time.</strong>
          <p>Choose a metric and time window. Each query uses your current collector and site permissions.</p>
        </div>
      )}
      {query && pending && <p role="status">Reading the selected time window…</p>}
      {reading && (
        <>
          <div className="metric-summary">
            <div>
              <strong>
                <bdi className="technical-value" dir="ltr">{reading.query.metric}</bdi>
              </strong>
              <span>
                {series.length} series · {reading.unit === "unspecified" ? "Unit unverified; raw values" : reading.unit}{" "}
                · {reading.query.step_seconds}s evaluation step
              </span>
            </div>
            <span className={expired || !online ? "metric-snapshot-stale" : "measurement-copy"}>
              {expired ? "Aging snapshot" : "Query snapshot"} ·{" "}
              <bdi className="technical-value" dir="ltr">{dateLabel(reading.as_of, true)}</bdi>
            </span>
          </div>
          {counterEligible ? (
            <div className="metric-options">
              <label className="inline-check">
                <input
                  type="checkbox"
                  checked={rateMode}
                  onChange={(e) => setRateMode(e.target.checked)}
                />
                Derive per-second counter rate (positive deltas only; raw samples retained in table)
              </label>
            </div>
          ) : null}
          <p className="measurement-copy">
            <bdi className="technical-value" dir="ltr">{dateLabel(reading.query.start, true)}</bdi> →{" "}
            <bdi className="technical-value" dir="ltr">{dateLabel(reading.query.end, true)}</bdi> · Current collector
            source freshness: {reading.sample_freshness.status.replaceAll("_", " ")}. Historical readings do not verify
            current device health.{" "}
            {rateMode
              ? "Per-second rate divides positive adjacent deltas and omits negative counter resets."
              : "Raw counters have no rate/reset conversion unless enabled above."}
          </p>
          {series.length ? (
            <div className="metric-body">
              <aside className="metric-series" aria-label="Metric series">
                <h3>Series{series.length > 1 ? " · select or overlay" : ""}</h3>
                {series.slice(seriesPage * 8, seriesPage * 8 + 8).map((item, i) => {
                  const absoluteIdx = seriesPage * 8 + i;
                  const latestNum = Number(item.values.at(-1)?.[1]);
                  const isPrimary = seriesIndex === absoluteIdx;
                  const isCompared = compared.includes(absoluteIdx);
                  return (
                    <div className="metric-series-row" key={JSON.stringify(item.metric)}>
                      <button
                        type="button"
                        className={isPrimary ? "is-selected" : ""}
                        aria-pressed={isPrimary}
                        onClick={() => {
                          setSeriesIndex(absoluteIdx);
                          setCompared((prev) => prev.filter((idx) => idx !== absoluteIdx));
                        }}
                      >
                        <span>{label(item)}</span>
                        <strong>
                          <bdi className="technical-value" dir="ltr">
                            {formatMetricDisplay(latestNum, reading.unit)}
                          </bdi>
                        </strong>
                      </button>
                      {series.length > 1 && !isPrimary ? (
                        <label className="metric-compare-toggle" title="Overlay on chart (up to 4)">
                          <input
                            type="checkbox"
                            aria-label={`Overlay ${label(item)}`}
                            checked={isCompared}
                            onChange={() => toggleCompare(absoluteIdx)}
                          />
                        </label>
                      ) : null}
                    </div>
                  );
                })}
                {series.length > 8 && (
                  <div className="report-actions">
                    <button
                      type="button"
                      className="button subtle"
                      disabled={!seriesPage}
                      onClick={() => setSeriesPage((value) => value - 1)}
                    >
                      Previous
                    </button>
                    <button
                      type="button"
                      className="button subtle"
                      disabled={(seriesPage + 1) * 8 >= series.length}
                      onClick={() => setSeriesPage((value) => value + 1)}
                    >
                      Next
                    </button>
                  </div>
                )}
                <p className="measurement-copy">
                  {Math.min(seriesPage * 8 + 1, series.length)}–{Math.min((seriesPage + 1) * 8, series.length)} of{" "}
                  {series.length}
                </p>
              </aside>
              <div className="metric-series-detail">
                <h3>{label(series[seriesIndex])}</h3>
                <MetricChart
                  key={`${reading.as_of}:${seriesIndex}:${rateMode}`}
                  series={series[seriesIndex]}
                  overlays={overlaySeries}
                  reading={reading}
                  rateMode={rateMode}
                />
              </div>
            </div>
          ) : (
            <div className="metric-empty" role="status">
              <strong>No returned readings in this time window.</strong>
              <p>Missing data remains unknown. A zero reading would appear as a measured value.</p>
            </div>
          )}
        </>
      )}
    </section>
  );
}

function SentinelTelemetryOverview({
  base,
  refreshKey,
  onOpenSentinel,
}: {
  base: string;
  refreshKey: string;
  onOpenSentinel?: () => void;
}) {
  const workspace = base.split("/").at(-1) || "";
  const [agents, setAgents] = useState<SentinelAgent[] | null>(null);
  const [error, setError] = useState("");
  useEffect(() => {
    const abort = new AbortController();
    setAgents(null);
    setError("");
    request<unknown>(`${base}/sentinel`, { signal: abort.signal })
      .then((res) => {
        if (abort.signal.aborted) return;
        if (!sentinelSnapshotCurrent(res, workspace)) {
          throw new Error("Sentinel telemetry summary could not be verified for this workspace.");
        }
        setAgents(res.agents);
      })
      .catch((cause: Error) => {
        if (!abort.signal.aborted) setError(cause.message);
      });
    return () => abort.abort();
  }, [base, workspace, refreshKey]);

  if (error) {
    return (
      <section className="metric-explorer" aria-label="Sentinel endpoint telemetry">
        <p className="error-banner" role="alert">{error}</p>
      </section>
    );
  }
  if (!agents) {
    return (
      <section className="metric-explorer" aria-label="Sentinel endpoint telemetry">
        <p role="status">Reading permitted Sentinel endpoint sample states…</p>
      </section>
    );
  }
  if (!agents.length) {
    return (
      <section className="metric-explorer" aria-label="Sentinel endpoint telemetry">
        <div className="metric-empty">
          <strong>No enrolled Sentinel endpoints in this scope.</strong>
          <p>Enroll a native AETHER SENTINEL agent to track endpoint sample cadence, queue depth, and capacity receipts.</p>
          {onOpenSentinel ? (
            <button type="button" className="button primary" onClick={onOpenSentinel}>
              Open Sentinel fleet
            </button>
          ) : null}
        </div>
      </section>
    );
  }
  return (
    <section className="metric-explorer" aria-label="Sentinel endpoint telemetry">
      <div className="metric-summary">
        <div>
          <strong>AETHER SENTINEL endpoint sample cadence</strong>
          <span>{agents.length} authorized endpoint(s) · reported queue and sample receipt evidence</span>
        </div>
        {onOpenSentinel ? (
          <button type="button" className="button secondary" onClick={onOpenSentinel}>
            Open Sentinel fleet
          </button>
        ) : null}
      </div>
      <div className="table-scroll metric-table-scroll" tabIndex={0} role="region" aria-label="Sentinel endpoint sample status">
        <table>
          <thead>
            <tr>
              <th scope="col">Hostname</th>
              <th scope="col">Site</th>
              <th scope="col">Latest sample state</th>
              <th scope="col">Latest sample received</th>
              <th scope="col" className="numeric-value">Metric queue</th>
              <th scope="col" className="numeric-value">Log queue</th>
            </tr>
          </thead>
          <tbody>
            {agents.map((a) => (
              <tr key={a.id}>
                <td><bdi className="technical-value" dir="ltr">{a.hostname}</bdi></td>
                <td>{a.site}</td>
                <td>{a.last_sample_state || "Not received"}</td>
                <td><bdi className="technical-value" dir="ltr">{dateLabel(a.last_sample_at, true)}</bdi></td>
                <td className="numeric-value">
                  {a.reported_queue
                    ? `${a.reported_queue.events} · ${formatMetricDisplay(a.reported_queue.bytes, "bytes")}`
                    : "Not reported"}
                </td>
                <td className="numeric-value">
                  {a.reported_logs?.queue
                    ? `${a.reported_logs.queue.events} · ${formatMetricDisplay(a.reported_logs.queue.bytes, "bytes")}`
                    : "Not reported"}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </section>
  );
}

export function MetricExplorer({
  base,
  refreshKey,
  live,
  onOpenSentinel,
}: {
  base: string;
  refreshKey: string;
  live: boolean;
  onOpenSentinel?: () => void;
}) {
  const id = useId();
  const [sourceKind, setSourceKind] = useState<"telegraf" | "sentinel">("telegraf");
  const [rows, setRows] = useState<Entity[]>([]);
  const [cursor, setCursor] = useState("");
  const [next, setNext] = useState("");
  const [selected, setSelected] = useState("");
  const [collector, setCollector] = useState<Entity | null>(null);
  const [search, setSearch] = useState("");
  const [open, setOpen] = useState(false);
  const [active, setActive] = useState(0);
  const [error, setError] = useState("");
  const [selectionError, setSelectionError] = useState("");
  const [retry, setRetry] = useState(0);
  const [pending, setPending] = useState(false);

  useEffect(() => {
    if (sourceKind !== "telegraf") return;
    const abort = new AbortController();
    setPending(true);
    setError("");
    const timer = setTimeout(
      () =>
        request<{ items: Entity[]; next_cursor?: string }>(
          `${base}/connectors?${new URLSearchParams({ limit: "100", sort: "id", cursor, q: search })}`,
          { signal: abort.signal },
        )
          .then((value) => {
            if (!abort.signal.aborted) {
              const matches = value.items.filter((row) => row.kind === "telegraf" && row.collector_config);
              setRows((previous) =>
                cursor ? [...previous, ...matches.filter((row) => !previous.some((old) => old.id === row.id))] : matches,
              );
              setNext(value.next_cursor || "");
            }
          })
          .catch((cause: Error) => {
            if (!abort.signal.aborted) {
              setRows([]);
              setNext("");
              setError(cause.message);
            }
          })
          .finally(() => {
            if (!abort.signal.aborted) setPending(false);
          }),
      150,
    );
    return () => {
      clearTimeout(timer);
      abort.abort();
    };
  }, [base, refreshKey, cursor, search, retry, sourceKind]);

  useEffect(() => {
    setCursor("");
    setNext("");
    setRows([]);
  }, [base, refreshKey]);

  useEffect(() => {
    setCollector(null);
    setSelectionError("");
    if (!selected || sourceKind !== "telegraf") return;
    const abort = new AbortController();
    request<Entity>(`${base}/connectors/${selected}`, { signal: abort.signal })
      .then((row) => {
        if (row.id !== selected || row.kind !== "telegraf" || !row.collector_config) {
          throw new Error("This collector no longer has an approved metric definition.");
        }
        if (!abort.signal.aborted) setCollector(row);
      })
      .catch((cause: Error) => {
        if (!abort.signal.aborted) setSelectionError(cause.message);
      });
    return () => abort.abort();
  }, [base, refreshKey, selected, retry, sourceKind]);

  useEffect(() => {
    if (open) document.getElementById(`${id}-option-${active}`)?.scrollIntoView({ block: "nearest" });
  }, [open, active, id]);

  function choose(row: Entity) {
    setSelected(row.id);
    setOpen(false);
    setActive(0);
  }
  function more() {
    if (!pending && next) setCursor(next);
  }
  const options = rows.length + (next ? 1 : 0);

  return (
    <div className="metrics-page">
      <div className="filter-tabs" role="group" aria-label="Telemetry source family">
        <button
          type="button"
          className={sourceKind === "telegraf" ? "selected" : ""}
          aria-pressed={sourceKind === "telegraf"}
          onClick={() => setSourceKind("telegraf")}
        >
          Telegraf collectors
        </button>
        <button
          type="button"
          className={sourceKind === "sentinel" ? "selected" : ""}
          aria-pressed={sourceKind === "sentinel"}
          onClick={() => setSourceKind("sentinel")}
        >
          Sentinel endpoints
        </button>
      </div>
      {sourceKind === "sentinel" ? (
        <SentinelTelemetryOverview base={base} refreshKey={refreshKey} onOpenSentinel={onOpenSentinel} />
      ) : (
        <>
          <div className="metric-collector-picker">
            <div className="collector-combobox">
              <label htmlFor={id}>Collector</label>
              <input
                id={id}
                maxLength={256}
                role="combobox"
                aria-expanded={open}
                aria-controls={`${id}-options`}
                aria-autocomplete="list"
                aria-activedescendant={open && options ? `${id}-option-${active}` : undefined}
                value={open ? search : String(collector?.name || "")}
                placeholder="Select or search collector…"
                onFocus={() => {
                  setOpen(true);
                  setSearch("");
                  setCursor("");
                  setActive(0);
                }}
                onBlur={() => setOpen(false)}
                onChange={(e) => {
                  setSearch(e.target.value);
                  setCursor("");
                  setNext("");
                  setRows([]);
                  setActive(0);
                  setOpen(true);
                }}
                onKeyDown={(e) => {
                  if (e.key === "Escape") {
                    e.preventDefault();
                    setOpen(false);
                  } else if (e.key === "ArrowDown" || e.key === "ArrowUp") {
                    e.preventDefault();
                    setOpen(true);
                    setActive((value) => (options ? (value + (e.key === "ArrowDown" ? 1 : -1) + options) % options : 0));
                  } else if (e.key === "Enter" && open) {
                    e.preventDefault();
                    if (rows[active]) choose(rows[active]);
                    else more();
                  }
                }}
              />
              {open && (
                <ul className="collector-options" id={`${id}-options`} role="listbox" aria-label="Approved collectors">
                  {rows.map((row, i) => (
                    <li
                      key={row.id}
                      id={`${id}-option-${i}`}
                      role="option"
                      aria-selected={active === i}
                      onMouseDown={(e) => e.preventDefault()}
                      onMouseEnter={() => setActive(i)}
                      onClick={() => choose(row)}
                    >
                      <strong>{String(row.name)}</strong>
                      <span>
                        {String(row.site || "Workspace")} · {String(row.state)}
                      </span>
                    </li>
                  ))}
                  {next && (
                    <li
                      role="option"
                      id={`${id}-option-${rows.length}`}
                      aria-selected={active === rows.length}
                      onMouseDown={(e) => e.preventDefault()}
                      onClick={more}
                    >
                      {pending ? "Loading…" : "Load more matching collectors"}
                    </li>
                  )}
                  {!rows.length && (
                    <li role="option" aria-selected={false}>
                      {pending ? "Searching authorized collectors…" : "No approved collector matches this search"}
                    </li>
                  )}
                </ul>
              )}
            </div>
            <p className="measurement-copy">
              {collector
                ? `${String(collector.site || "Workspace")} · ${String(collector.state)}`
                : selected
                  ? "Checking selected collector authority…"
                  : "Current workspace and site permissions"}
            </p>
          </div>
          {pending && <p role="status">Refreshing scoped collector options…</p>}
          {(error || selectionError) && (
            <p className="error-banner" role="alert">
              {error || selectionError}{" "}
              <button type="button" className="button subtle" onClick={() => setRetry((value) => value + 1)}>
                Retry
              </button>
            </p>
          )}
          {collector ? (
            <CollectorMetricExplorer
              key={`${base}:${collector.id}:${(collector.collector_config as Definition).definition_hash}`}
              connector={collector}
              base={base}
              live={live}
            />
          ) : (
            <section className="metric-empty">
              <strong>
                {selected ? "Reading the selected collector." : "Choose a collector to explore its signals."}
              </strong>
              <p>
                {live
                  ? "Workspace event connection is live."
                  : "Workspace event connection is paused or reconnecting."}{" "}
                Collector freshness is verified after a metric query.
              </p>
              <div className="collector-quick-pivots">
                {rows.slice(0, 5).map((row) => (
                  <button type="button" className="log-start-pivot" key={row.id} onClick={() => choose(row)}>
                    <strong>{String(row.name)}</strong>
                    <span>
                      {String(row.site || "Workspace")} · {String(row.state)}
                    </span>
                  </button>
                ))}
              </div>
              {!pending && !rows.length && (
                <p>
                  No approved Telegraf collector is visible in these results. Search by name or load further options in
                  the collector picker.
                </p>
              )}
            </section>
          )}
        </>
      )}
    </div>
  );
}
