import { formatMetricDisplay, metricNumber } from "./operationalFormatting";
import { useEffect, useId, useMemo, useRef, useState } from "react";
import { boundsLabel, carryNotice, intentFromFields, metricWindowFields, type WindowIntent } from "./evidenceWindow";
import { APIError, dateLabel, request, type Entity } from "./api";
import { collectorResponseCurrent, type SampleFreshness } from "./collectorEvidence";

export type RatePoint = { at: number; value: number; text: string };
export type SeriesStats = { count: number; min: number; max: number; mean: number; last: number };

// Derives per-second delta rates across monotonic counter points, recording
// negative counter resets and skipping gaps longer than maxGapSeconds.
export function deriveCounterRate(
  values: [number, string][],
  maxGapSeconds = 900,
): { points: RatePoint[]; resets: number } {
  const points: RatePoint[] = [];
  let resets = 0;
  for (let i = 1; i < values.length; i += 1) {
    const [prevAt, prevRaw] = values[i - 1];
    const [curAt, curRaw] = values[i];
    const prev = Number(prevRaw);
    const cur = Number(curRaw);
    const dt = curAt - prevAt;
    if (!Number.isFinite(prev) || !Number.isFinite(cur) || !Number.isFinite(dt) || dt <= 0 || dt > maxGapSeconds) continue;
    const delta = cur - prev;
    if (delta < 0) {
      resets += 1;
      continue;
    }
    const rate = delta / dt;
    if (!Number.isFinite(rate)) continue;
    points.push({ at: curAt, value: rate, text: rate.toPrecision(6) });
  }
  return { points, resets };
}

// Welford online mean avoids intermediate sum overflow on extreme float samples.
export function computeSeriesStats(points: { value: number }[]): SeriesStats | null {
  const finite = points.map((p) => p.value).filter((v) => Number.isFinite(v));
  if (!finite.length) return null;
  let min = Infinity;
  let max = -Infinity;
  let mean = 0;
  for (let i = 0; i < finite.length; i += 1) {
    const v = finite[i];
    if (v < min) min = v;
    if (v > max) max = v;
    mean += (v - mean) / (i + 1);
  }
  return { count: finite.length, min, max, mean, last: finite[finite.length - 1] };
}

export function formatChartValue(raw: number, unit: string): string {
  return unit ? formatMetricDisplay(raw, unit) : metricNumber(raw);
}

export type Definition = { template: string; asset_id: string; definition_hash: string; revision: number };
export type Series = { metric: Record<string, string>; values: [number, string][] };
export type Reading = { connector_id: string; asset_id: string; definition_hash: string; revision: number; as_of: string; sample_freshness: SampleFreshness; heartbeat_status: string; series: { status: string; data: { resultType: string; result: Series[] } }; query: { metric: string; start: string; end: string; step_seconds: number; max_points_per_series: number; max_series: number }; unit: string; unit_status: string };
export type Query = { metric: string; window: string; start: string; end: string };
const defaults: Record<string, string> = { host_linux: "telegraf_cpu_usage_idle", snmp_v3: "telegraf_snmp_uptime_ticks", vsphere: "telegraf_vsphere_vm_cpu_usage_average", probe_http: "telegraf_http_response_response_time", probe_tcp: "telegraf_net_response_response_time", probe_service: "telegraf_http_response_response_time" };
const suggestions = ["telegraf_cpu_usage_idle", "telegraf_cpu_usage_user", "telegraf_mem_used_percent", "telegraf_disk_used_percent", "telegraf_net_bytes_recv", "telegraf_net_bytes_sent", "telegraf_snmp_uptime_ticks", "telegraf_http_response_response_time", "telegraf_net_response_response_time", "telegraf_dns_query_query_time_ms", "telegraf_x509_cert_expiry"];
const label = (series: Series) => Object.entries(series.metric).filter(([key]) => !["__name__", "workspace_id", "connector_id", "asset_id"].includes(key)).map(([key, value]) => `${key}: ${value}`).join(" · ") || "Default series";

export function verifyReading(value: Reading, connector: Entity, definition: Definition, query: Query, workspace: string): boolean {
  if (!collectorResponseCurrent(value, connector, definition) || value.series?.status !== "success" || value.series?.data?.resultType !== "matrix" || !Array.isArray(value.series.data.result) || value.query?.metric !== query.metric || value.query.max_points_per_series !== 61 || value.query.max_series !== 256 || !Number.isInteger(value.query.step_seconds) || value.query.step_seconds < 5 || value.query.step_seconds > 1440 || typeof value.unit !== "string" || !["template_field_contract", "unverified"].includes(value.unit_status)) return false;
  const start = Date.parse(value.query.start) / 1000, end = Date.parse(value.query.end) / 1000;
  if (!Number.isFinite(start) || !Number.isFinite(end) || end <= start || end - start > 86400.001 || end > Date.parse(value.as_of) / 1000 + .001 || value.series.data.result.length > 256) return false;
  if (query.window === "custom") {
    if (Math.abs(start - Date.parse(query.start)/1000) > .001 || Math.abs(end - Date.parse(query.end)/1000) > .001) return false;
  } else if (Math.abs(end - start - ({ "15m": 900, "1h": 3600, "6h": 21600, "24h": 86400 }[query.window] || 0)) > .001 || Math.abs(end - Date.parse(value.as_of)/1000) > .001) return false;
  const identities = new Set<string>();
  for (const series of value.series.data.result) {
    if (!series || typeof series.metric !== "object" || series.metric === null || series.metric.__name__ !== query.metric || series.metric.workspace_id !== workspace || series.metric.connector_id !== connector.id || series.metric.asset_id !== definition.asset_id || series.metric.site !== (connector.site || "") || Object.values(series.metric).some((v) => typeof v !== "string") || !Array.isArray(series.values) || !series.values.length || series.values.length > 61) return false;
    const identity = JSON.stringify(Object.entries(series.metric).sort());
    if (identities.has(identity)) return false; identities.add(identity);
    let previous = -Infinity;
    for (const point of series.values) {
      if (!Array.isArray(point) || point.length !== 2 || typeof point[0] !== "number" || !Number.isFinite(point[0]) || point[0] <= previous || point[0] < start - .001 || point[0] > end + .001 || typeof point[1] !== "string" || !point[1].trim() || !Number.isFinite(Number(point[1]))) return false;
      previous = point[0];
    }
  }
  return true;
}

function MetricChart({ series, overlays = [], reading }: { series: Series; overlays?: Series[]; reading: Reading }) {
  const [point, setPoint] = useState(series.values.length - 1);
  const [viewport, setViewport] = useState<[number, number] | null>(null);
  const [drag, setDrag] = useState<[number, number] | null>(null);
  const title = useId();
  const fullStart = Date.parse(reading.query.start) / 1000, fullEnd = Date.parse(reading.query.end) / 1000;
  const [start, end] = viewport || [fullStart, fullEnd];
  const selected = [series, ...overlays];
  const datasets = selected.map(item => item.values.map(([at, text]) => ({ at, value: Number(text), text })));
  const samples = datasets[0], visible = datasets.flat().filter(sample => sample.at >= start && sample.at <= end);
  const values = visible.length ? visible : datasets.flat();
  const low = Math.min(...values.map(p => p.value)), high = Math.max(...values.map(p => p.value));
  const scale = Math.max(Math.abs(low), Math.abs(high), 1), lo = low / scale, hi = high / scale;
  const x = (at: number) => 76 + (at - start) * 674 / (end - start);
  const y = (value: number) => hi === lo ? 130 : 214 - (value / scale - lo) * 170 / (hi - lo);
  const paths = datasets.map(data => {
    const lines: string[][] = [[]];
    data.filter(sample => sample.at >= start && sample.at <= end).forEach((sample, index, rows) => {
      if (index && sample.at - rows[index - 1].at > reading.query.step_seconds * 1.5) lines.push([]);
      lines.at(-1)!.push(`${x(sample.at)},${y(sample.value)}`);
    });
    return lines.filter(line => line.length > 1);
  });
  const focused = samples[Math.min(point, samples.length - 1)];
  const gaps = Math.max(0, Math.floor((fullEnd - fullStart) / reading.query.step_seconds) + 1 - samples.length);
  const pointerTime = (event: React.PointerEvent<SVGSVGElement>) => {
    const rect = event.currentTarget.getBoundingClientRect();
    return start + Math.max(0, Math.min(1, ((event.clientX - rect.left) / rect.width * 780 - 76) / 674)) * (end - start);
  };
  return <div className="metric-chart">
    <div className="metric-zoom-controls"><span>{viewport ? "Zoomed chart" : "Full query window"} · Move pointer to inspect; drag to zoom</span>{viewport && <button type="button" className="button" onClick={() => setViewport(null)}>Reset chart zoom</button>}</div>
    <svg viewBox="0 0 780 262" role="img" aria-labelledby={title}
      onPointerDown={event => { if (event.button !== 0) return; event.currentTarget.setPointerCapture(event.pointerId); const at = pointerTime(event); setDrag([at, at]); }}
      onPointerMove={event => { const at = pointerTime(event); let nearest = 0; samples.forEach((sample, index) => { if (Math.abs(sample.at - at) < Math.abs(samples[nearest].at - at)) nearest = index; }); setPoint(nearest); if (drag) setDrag([drag[0], at]); }}
      onPointerUp={event => { if (drag) { const at = pointerTime(event), from = Math.min(at, drag[0]), to = Math.max(at, drag[0]); if (to - from >= reading.query.step_seconds * 2) setViewport([from, to]); setDrag(null); event.currentTarget.releasePointerCapture(event.pointerId); } }}
      onLostPointerCapture={() => setDrag(null)}>
      <title id={title}>{reading.query.metric} in {reading.unit}; {selected.length} overlaid series; {samples.length} readings from {dateLabel(reading.query.start, true)} to {dateLabel(reading.query.end, true)}. {gaps} evaluation slots have no returned reading. Exact values and keyboard inspection are below.</title>
      {[0, 1, 2].map(i => <g key={i}><line x1="76" x2="750" y1={44 + i * 85} y2={44 + i * 85} className="metric-gridline" /><text x="66" y={48 + i * 85} textAnchor="end">{low !== high || i === 1 ? metricNumber(i === 0 ? high : i === 2 ? low : low / 2 + high / 2, reading.unit) : ""}</text></g>)}
      <line x1="76" x2="750" y1="215" y2="215" className="metric-axis" />
      {[start, start + (end - start) / 2, end].map((at, i) => <text key={i} x={x(at)} y="243" textAnchor={i === 0 ? "start" : i === 2 ? "end" : "middle"}>{dateLabel(new Date(at * 1000).toISOString())}</text>)}
      {paths.map((lines, index) => <g key={index} className={`metric-overlay series-${index}`}>{lines.map((line, i) => <polyline key={i} points={line.join(" ")} className="metric-line" />)}{datasets[index].filter(sample => sample.at >= start && sample.at <= end).map(sample => <circle key={sample.at} cx={x(sample.at)} cy={y(sample.value)} r={sample.at === focused.at ? 4 : 2} className="metric-point"><title>{label(selected[index])} · {dateLabel(new Date(sample.at * 1000).toISOString(), true)} · {sample.text} {reading.unit}</title></circle>)}</g>)}
      {focused.at >= start && focused.at <= end && <line x1={x(focused.at)} x2={x(focused.at)} y1="32" y2="215" className="metric-crosshair" />}
      {drag && <rect className="metric-zoom-selection" x={x(Math.min(...drag))} y="32" width={Math.abs(x(drag[1]) - x(drag[0]))} height="183" />}
    </svg>
    <div className="metric-readout"><label>Inspect reading<input type="range" min={0} max={samples.length - 1} value={point} onChange={event => setPoint(Number(event.target.value))} /></label>
      <div className="metric-overlay-readouts">{selected.map((item, index) => {
        const nearest = datasets[index].reduce((best, sample) => Math.abs(sample.at - focused.at) < Math.abs(best.at - focused.at) ? sample : best);
        const present = Math.abs(nearest.at - focused.at) <= reading.query.step_seconds / 2;
        return <output key={index} className={`series-${index}`} title={present ? `Exact reading: ${nearest.text} ${reading.unit}` : "No returned reading at this evaluation clock"}><span>{label(item)}</span><bdi className="technical-value" dir="ltr">{present ? metricNumber(nearest.value, reading.unit) : "No returned reading"}</bdi> {present ? reading.unit : ""} · <bdi className="technical-value" dir="ltr">{dateLabel(new Date((present ? nearest.at : focused.at) * 1000).toISOString(), true)}</bdi></output>;
      })}</div>
    </div>
    <p className="measurement-copy">{samples.length} returned readings · {gaps} slots without a returned reading in the primary series.</p>
    <details className="measurement-copy"><summary>Reading methodology</summary>Lines break across missing slots. Store clocks and resolution do not establish source sampling intervals or availability. Overlays share this metric and unit; chart zoom does not issue a new query.</details>
    <details className="metric-readings"><summary>Exact readings</summary><div className="table-scroll metric-table-scroll" tabIndex={0} role="region" aria-label="Exact metric readings · scroll to view all columns"><table aria-label="Exact metric readings"><thead><tr><th>Series</th><th>Evaluation clock (UTC)</th><th className="numeric-value">Raw value</th><th>Unit</th></tr></thead><tbody>{selected.flatMap((item, index) => datasets[index].map(sample => <tr key={`${index}:${sample.at}`}><td>{label(item)}</td><td><bdi className="technical-value" dir="ltr">{new Date(sample.at * 1000).toISOString()}</bdi></td><td className="numeric-value"><bdi className="technical-value" dir="ltr">{sample.text}</bdi></td><td>{reading.unit}</td></tr>))}</tbody></table></div></details>
  </div>;
}

type MetricIntent = { draft: Query | null; query: Query | null; interval: number; overlays: string[] };
const emptyIntent: MetricIntent = { draft: null, query: null, interval: 0, overlays: [] };
const seriesKey = (series: Series) => JSON.stringify(Object.entries(series.metric).sort(([a], [b]) => a < b ? -1 : a > b ? 1 : 0));

// This component is keyed to the authorized binding. Only operator intent
// survives revalidation; unmounting the workbench aborts reads and drops samples.
export function CollectorMetricExplorer({ connector, base, live, window: carried, onWindow }: {
  connector: Entity | null; base: string; live: boolean;
  window?: WindowIntent | null; onWindow?: (next: WindowIntent) => void;
}) {
  // A carried window seeds the first query only. It is applied when the metric
  // control can express it; otherwise the workbench keeps its own default and
  // reports the mismatch rather than approximating the interval.
  const [intent, setIntentState] = useState<MetricIntent>(() => {
    const fields = metricWindowFields(carried ?? null, Date.now());
    return fields ? { ...emptyIntent, draft: { metric: "", ...fields } } : emptyIntent;
  });
  const setIntent: typeof setIntentState = (value) => setIntentState((prev) => {
    const next = typeof value === "function" ? value(prev) : value;
    // Report the operator's applied range so it survives leaving this view.
    if (next.query && onWindow) {
      const applied = intentFromFields(next.query.window, next.query.start, next.query.end);
      if (applied) onWindow(applied);
    }
    return next;
  });
  const unsupported = carried && !metricWindowFields(carried, Date.now());
  return <>
    {carryNotice(carried ?? null, "metrics") && <p className="measurement-copy" role="status">{carryNotice(carried ?? null, "metrics")}</p>}
    {unsupported && <p className="measurement-copy" role="status">
      The interval carried from another tool cannot be applied to metrics — {boundsLabel(carried, Date.now())} is outside what this control accepts. Choose a supported window; no range was changed for you.
    </p>}
    {connector ? <MetricWorkbench connector={connector} base={base} live={live} intent={intent} setIntent={setIntent} />
      : <p role="status">Checking selected collector authority…</p>}
  </>;
}

function MetricWorkbench({ connector, base, live, intent, setIntent }: {
  connector: Entity; base: string; live: boolean; intent: MetricIntent; setIntent: React.Dispatch<React.SetStateAction<MetricIntent>>;
}) {
  const definition = connector.collector_config as Definition;
  const { query, interval } = intent;
  const draft = intent.draft ?? { metric: defaults[definition.template] || suggestions[0], window: "1h", start: "", end: "" };
  const setDraft = (draft: Query) => setIntent(prev => ({ ...prev, draft }));
  const [reading, setReading] = useState<Reading | null>(null), [error, setError] = useState("");
  const [refresh, setRefresh] = useState(0), [pending, setPending] = useState(false), [seriesPage, setSeriesPage] = useState(0);
  const [online, setOnline] = useState(navigator.onLine), [foreground, setForeground] = useState(document.visibilityState === "visible");
  const [completed, setCompleted] = useState(0), [clock, setClock] = useState(Date.now());
  const datalist = useId();
  const generation = useRef(0);
  useEffect(() => {
    const update = () => { setOnline(navigator.onLine); setForeground(document.visibilityState === "visible"); };
    window.addEventListener("online", update); window.addEventListener("offline", update); document.addEventListener("visibilitychange", update);
    return () => { window.removeEventListener("online", update); window.removeEventListener("offline", update); document.removeEventListener("visibilitychange", update); };
  }, []);
  useEffect(() => {
    if (!query || !online || !foreground) return;
    const abort = new AbortController(); const ticket = ++generation.current;
    setReading(null); setPending(true); setError(""); setCompleted(0);
    const params = new URLSearchParams({metric:query.metric});
    if (query.window === "custom") { params.set("start",query.start); params.set("end",query.end); } else params.set("window",query.window);
    request<Reading>(`${base}/connectors/${connector.id}/telemetry?${params}`, {signal:abort.signal})
      .then(value => {
        if (abort.signal.aborted || ticket !== generation.current) return;
        if (!verifyReading(value, connector, definition, query, base.split("/").at(-1) || "")) throw new Error("The returned query does not match the current collector and time window. Refresh the collector.");
        setReading(value); setSeriesPage(0);
        const first = value.series.data.result[0];
        if (first) setIntent(prev => prev.overlays.length || prev.query !== query ? prev : { ...prev, overlays: [seriesKey(first)] });
      })
      .catch((cause: Error) => {
        if (abort.signal.aborted || ticket !== generation.current) return;
        setReading(null); setError(cause.message);
        if (cause instanceof APIError && [401, 403, 404].includes(cause.status)) { setPending(false); setIntent(emptyIntent); }
      })
      .finally(() => { if (!abort.signal.aborted && ticket === generation.current) { setPending(false); setCompleted(Date.now()); } });
    return () => { abort.abort(); generation.current++; };
  }, [query, refresh, base, connector.id, definition.definition_hash, online, foreground]);
  useEffect(() => {
    if (!query || !interval || !completed || !live || !online || !foreground || query.window === "custom") return;
    const timer = setTimeout(() => setRefresh((value) => value+1), interval*1000);
    return () => clearTimeout(timer);
  }, [query, interval, completed, live, online, foreground]);
  useEffect(() => {
    if (!reading || !foreground) return;
    const timer = window.setInterval(() => setClock(Date.now()), 1000);
    return () => clearInterval(timer);
  }, [reading, foreground]);
  const series = reading?.series.data.result || [];
  // Indexes are response-local. Re-match by labels, in operator selection order.
  const keys = useMemo(() => reading?.series.data.result.map(seriesKey) ?? [], [reading]);
  const matched = intent.overlays.map(key => keys.indexOf(key)).filter(i => i >= 0);
  const overlayIndices = matched.length ? matched : [0];
  const seriesIndex = overlayIndices[0];
  const expired = !!reading && (clock - Date.parse(reading.as_of) > Math.max(interval || 60, 60)*1000);
  function submit(event: React.FormEvent) {
    event.preventDefault(); setError("");
    if (!/^telegraf_[A-Za-z0-9_]{1,131}$/.test(draft.metric)) { setError("Supply an exact Telegraf metric name."); return; }
    const next = {...draft};
    if (draft.window === "custom") {
      const timezoneClock = /^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(?:\.\d{1,9})?(?:Z|[+-]\d{2}:\d{2})$/;
      if (!timezoneClock.test(draft.start) || !timezoneClock.test(draft.end)) { setError("Supply start and end timestamps including seconds and timezone, for example 2026-11-14T08:00:00Z."); return; }
      const start = Date.parse(draft.start), end = Date.parse(draft.end), now = Date.now();
      if (!Number.isFinite(start) || !Number.isFinite(end) || end-start < 300000 || end-start > 86400000 || end > now || start < now-30*86400000) { setError("Choose a timezone interval of 5 minutes to 24 hours within the past 30 days."); return; }
      next.start = new Date(start).toISOString(); next.end = new Date(end).toISOString();
    }
    setIntent(prev => ({ ...prev, query: next, overlays: next.metric === prev.query?.metric ? prev.overlays : [] })); setRefresh((value) => value+1);
  }
  return <section className="metric-explorer" aria-label="Metric explorer">
    <form className="metric-query" onSubmit={submit}>
      <label>Metric<input data-technical dir="ltr" list={datalist} required maxLength={140} value={draft.metric} onChange={(event) => setDraft({...draft, metric:event.target.value})} /><datalist id={datalist}>{suggestions.map((name) => <option key={name} value={name} />)}</datalist></label>
      <label>Time window<select value={draft.window} onChange={(event) => setDraft({...draft, window:event.target.value, ...(event.target.value === "custom" ? { start: new Date(Date.now() - 3600000).toISOString(), end: new Date(Date.now() - 60000).toISOString() } : {})})}><option value="15m">Last 15 minutes</option><option value="1h">Last hour</option><option value="6h">Last 6 hours</option><option value="24h">Last 24 hours</option><option value="custom">Historical interval</option></select></label>
      <label>Refresh<select value={interval} disabled={!live || draft.window === "custom"} onChange={(event) => { const seconds = Number(event.target.value); setIntent(prev => ({ ...prev, interval: seconds })); }}><option value={0}>Manual</option><option value={30}>Every 30 seconds</option><option value={60}>Every minute</option><option value={300}>Every 5 minutes</option></select></label>
      <button className="button primary" disabled={pending || !online || !foreground}>{pending ? "Reading…" : "Run query"}</button>
      {draft.window === "custom" && <div className="metric-range"><label>Start (UTC)<input type="datetime-local" data-technical dir="ltr" required value={draft.start.slice(0,16)} onChange={event => setDraft({...draft, start:event.target.value ? `${event.target.value}:00Z` : ""})} /></label><label>End (UTC)<input type="datetime-local" data-technical dir="ltr" required value={draft.end.slice(0,16)} onChange={event => setDraft({...draft, end:event.target.value ? `${event.target.value}:00Z` : ""})} /></label><p className="form-note">UTC · 5 minutes to 24 hours, within the past 30 days.</p></div>}
    </form>
    {error && <p className="error-banner" role="alert">{error}</p>}
    {(!online || !foreground) && <p className="warning-banner" role="status">Queries paused while {online ? "this console is in the background" : "the browser is offline"}. Displayed readings are retained snapshots.</p>}
    {!query && <div className="metric-empty"><strong>Read the signal over time.</strong><p>Choose a metric and time window. Each query uses your current collector and site permissions.</p></div>}
    {query && pending && <p role="status">Reading the selected time window…</p>}
    {reading && <>
      <div className="metric-summary"><div><strong><bdi className="technical-value" dir="ltr">{reading.query.metric}</bdi></strong><span>{series.length} series · {reading.unit === "unspecified" ? "Unit unverified; raw values" : reading.unit} · {reading.query.step_seconds}s evaluation step</span></div><span className={expired || !online ? "metric-snapshot-stale" : "measurement-copy"}>{expired ? "Aging snapshot" : "Query snapshot"} · <bdi className="technical-value" dir="ltr">{dateLabel(reading.as_of, true)}</bdi></span></div>
      <p className="measurement-copy"><bdi className="technical-value" dir="ltr">{dateLabel(reading.query.start, true)}</bdi> → <bdi className="technical-value" dir="ltr">{dateLabel(reading.query.end, true)}</bdi> · Current collector source freshness: {reading.sample_freshness.status.replaceAll("_"," ")}. </p>
      {intent.overlays.length > matched.length && <p role="status">Some selected series were not returned.{series.length > 0 && !matched.length ? " Showing the first available series." : ""}</p>}
      {series.length ? <div className="metric-body"><aside className="metric-series" aria-label="Metric series"><h2>Series · overlay up to four</h2>{series.slice(seriesPage*8,seriesPage*8+8).map((item,i) => <button type="button" className={overlayIndices.includes(seriesPage*8+i) ? "is-selected" : ""} aria-pressed={overlayIndices.includes(seriesPage*8+i)} disabled={overlayIndices.length >= 4 && !overlayIndices.includes(seriesPage*8+i)} key={JSON.stringify(item.metric)} onClick={() => { const index = seriesPage*8+i; const next = overlayIndices.includes(index) ? overlayIndices.length > 1 ? overlayIndices.filter(value => value !== index) : overlayIndices : [...overlayIndices, index]; setIntent(prev => ({ ...prev, overlays: next.map(i => keys[i]) })); }}><span>{label(item)}</span><strong><bdi className="technical-value" dir="ltr">{metricNumber(Number(item.values.at(-1)?.[1]), reading.unit)}</bdi></strong></button>)}{series.length > 8 && <div className="report-actions"><button type="button" className="button subtle" disabled={!seriesPage} onClick={() => setSeriesPage((value) => value-1)}>Previous</button><button type="button" className="button subtle" disabled={(seriesPage+1)*8 >= series.length} onClick={() => setSeriesPage((value) => value+1)}>Next</button></div>}<p className="measurement-copy">{Math.min(seriesPage*8+1,series.length)}–{Math.min((seriesPage+1)*8,series.length)} of {series.length}</p></aside><div className="metric-series-detail"><h3>{label(series[seriesIndex])}</h3><MetricChart key={`${reading.as_of}:${seriesIndex}`} series={series[seriesIndex]} overlays={overlayIndices.filter(index => index !== seriesIndex).map(index => series[index])} reading={reading} /></div></div> : <div className="metric-empty" role="status"><strong>No returned readings in this time window.</strong><p>Missing data remains unknown. A zero reading would appear as a measured value.</p></div>}
    </>}
  </section>;
}

export function MetricExplorer({ base, refreshKey, live, window: carried, onWindow }: {
  base: string; refreshKey: string; live: boolean;
  window?: WindowIntent | null; onWindow?: (next: WindowIntent) => void;
}) {
  const id = useId();
  const [rows, setRows] = useState<Entity[]>([]), [cursor, setCursor] = useState(""), [next, setNext] = useState("");
  const [selected, setSelected] = useState(""), [search, setSearch] = useState(""), [open, setOpen] = useState(false), [active, setActive] = useState(0);
  const [error, setError] = useState(""), [selectionError, setSelectionError] = useState(""), [retry, setRetry] = useState(0), [pending, setPending] = useState(false);
  useEffect(() => {
    const abort = new AbortController(); setPending(true); setError("");
    const timer = setTimeout(() => request<{ items: Entity[]; next_cursor?: string }>(`${base}/connectors?${new URLSearchParams({ limit: "100", sort: "id", cursor, q: search })}`, { signal: abort.signal })
      .then(value => {
        if (!abort.signal.aborted) {
          const matches = value.items.filter(row => row.kind === "telegraf" && row.collector_config);
          setRows(previous => cursor ? [...previous, ...matches.filter(row => !previous.some(old => old.id === row.id))] : matches);
          setNext(value.next_cursor || "");
        }
      }).catch((cause: Error) => { if (!abort.signal.aborted) { setRows([]); setNext(""); setError(cause.message); } })
      .finally(() => { if (!abort.signal.aborted) setPending(false); }), 150);
    return () => { clearTimeout(timer); abort.abort(); };
  }, [base, refreshKey, cursor, search, retry]);
  useEffect(() => { setCursor(""); setNext(""); setRows([]); }, [base, refreshKey]);
  const checkKey = JSON.stringify([base, selected, refreshKey, retry]);
  const [selection, setSelection] = useState<{ id: string; binding: string; checked: string; row: Entity | null } | null>(null);
  const session = selection?.id === selected ? selection : null;
  const collector = session?.checked === checkKey ? session.row : null;
  useEffect(() => {
    setSelectionError("");
    setSelection(prev => prev?.id === selected ? { ...prev, checked: "", row: null } : null);
    if (!selected) return;
    const abort = new AbortController();
    request<Entity>(`${base}/connectors/${selected}`, { signal: abort.signal }).then(row => {
      if (abort.signal.aborted) return;
      const def = row.collector_config as Definition | undefined;
      if (row.id !== selected || row.kind !== "telegraf" || !def?.asset_id || !def.definition_hash || !Number.isSafeInteger(def.revision) || def.revision < 1) throw new Error("This collector no longer has an approved metric definition.");
      const binding = JSON.stringify([base, selected, row.site, def.asset_id, def.template, def.definition_hash, def.revision]);
      setSelection({ id: selected, binding, checked: checkKey, row });
    }).catch((cause: Error) => { if (!abort.signal.aborted) { setSelection(null); setSelectionError(cause.message); } });
    return () => abort.abort();
  }, [base, selected, checkKey]);
  useEffect(() => { if (open) document.getElementById(`${id}-option-${active}`)?.scrollIntoView({ block: "nearest" }); }, [open, active, id]);
  function choose(row: Entity) { setSelected(row.id); setOpen(false); setActive(0); }
  function more() { if (!pending && next) setCursor(next); }
  const options = rows.length + (next ? 1 : 0);
  return <div className="metrics-page"><div className="metric-collector-picker"><div className="collector-combobox"><label htmlFor={id}>Collector</label><input id={id} maxLength={256} role="combobox" aria-expanded={open} aria-controls={`${id}-options`} aria-autocomplete="list" aria-activedescendant={open && options ? `${id}-option-${active}` : undefined} value={open ? search : collector?.name || ""} placeholder="Select or search collector…"
    onFocus={() => { setOpen(true); setSearch(""); setCursor(""); setActive(0); }}
    onBlur={() => setOpen(false)}
    onChange={e => { setSearch(e.target.value); setCursor(""); setNext(""); setRows([]); setActive(0); setOpen(true); }}
    onKeyDown={e => {
      if (e.key === "Escape") { e.preventDefault(); setOpen(false); }
      else if (e.key === "ArrowDown" || e.key === "ArrowUp") { e.preventDefault(); setOpen(true); setActive(value => options ? (value + (e.key === "ArrowDown" ? 1 : -1) + options) % options : 0); }
      else if (e.key === "Enter" && open) { e.preventDefault(); if (rows[active]) choose(rows[active]); else more(); }
    }} />
    {open && <ul className="collector-options" id={`${id}-options`} role="listbox" aria-label="Approved collectors">{rows.map((row,i) => <li key={row.id} id={`${id}-option-${i}`} role="option" aria-selected={active === i} onMouseDown={e => e.preventDefault()} onMouseEnter={() => setActive(i)} onClick={() => choose(row)}><strong>{row.name}</strong><span>{row.site || "Workspace"} · {row.state}</span></li>)}{next && <li role="option" id={`${id}-option-${rows.length}`} aria-selected={active === rows.length} onMouseDown={e => e.preventDefault()} onClick={more}>{pending ? "Loading…" : "Load more matching collectors"}</li>}{!rows.length && <li role="option" aria-selected={false}>{pending ? "Searching authorized collectors…" : "No approved collector matches this search"}</li>}</ul>}
  </div><p className="measurement-copy">{collector ? `${collector.site || "Workspace"} · ${collector.state}` : selectionError ? "Selected collector unavailable" : selected ? "Checking selected collector authority…" : "Current workspace and site permissions"}</p></div>
    {pending && <p role="status">Refreshing scoped collector options…</p>}
    {(error || selectionError) && <p className="error-banner" role="alert">{error || selectionError} <button className="button subtle" onClick={() => setRetry(value => value + 1)}>Retry</button></p>}
    {session ? <CollectorMetricExplorer key={session.binding} connector={collector} base={base} live={live} window={carried} onWindow={onWindow} /> : <section className="metric-empty"><strong>{selectionError ? "Selected collector unavailable." : selected ? "Reading the selected collector." : "Choose a collector to explore its signals."}</strong><p>{live ? "Workspace event connection is live." : "Workspace event connection is paused or reconnecting."} Collector freshness is verified after a metric query.</p><div className="collector-quick-pivots">{rows.slice(0,5).map(row => <button type="button" className="log-start-pivot" key={row.id} onClick={() => choose(row)}><strong>{row.name}</strong><span>{row.site || "Workspace"} · {row.state}</span></button>)}</div>{!pending && !rows.length && <p>No approved Telegraf collector is visible in these results. Search by name or load further options in the collector picker.</p>}</section>}
  </div>;
}
