import { useEffect, useState } from "react";
import { dateLabel, request, type Entity } from "./api";
import { verifyReading, type Definition, type Reading } from "./MetricExplorer";
import { infrastructureValue } from "./infrastructureReading";
import { metricNumber } from "./operationalFormatting";
import type { View } from "./navigation";
import { summaryFreshness } from "./commandSummary";

const metrics = [
  { key: "cpu", label: "Compute", metric: "telegraf_cpu_usage_idle", detail: "Total CPU busy" },
  { key: "memory", label: "Memory", metric: "telegraf_mem_used_percent", detail: "Memory used" },
  { key: "disk", label: "Storage", metric: "telegraf_disk_used_percent", detail: "Root filesystem used" },
] as const;
type Value = { state: string; value?: number; at?: string; detail?: string; sampleAt?: string; asOf?: string };

// Three queries for one explicitly selected, approved collector; never an estate
// average or an implicit fleet fan-out. Reuse the metric explorer's scope fences.
export function CommandInfrastructure({ base, authorityKey, refreshKey, onNavigate }: {
  base: string; authorityKey: string; refreshKey: string; onNavigate: (view: View) => void;
}) {
  const identity = JSON.stringify([base, authorityKey]);
  const [page, setPage] = useState<{ key: string; rows?: Entity[]; error?: string; more?: boolean }>({ key: "" });
  const [selection, setSelection] = useState({ key: "", id: "" });
  const [retry, setRetry] = useState(0);
  const [cycle, setCycle] = useState(0);
  const [online, setOnline] = useState(() => navigator.onLine && document.visibilityState !== "hidden");
  useEffect(() => {
    const changed = () => setOnline(navigator.onLine && document.visibilityState !== "hidden");
    window.addEventListener("online", changed); window.addEventListener("offline", changed); document.addEventListener("visibilitychange", changed);
    return () => { window.removeEventListener("online", changed); window.removeEventListener("offline", changed); document.removeEventListener("visibilitychange", changed); };
  }, []);
  useEffect(() => {
    if (!online) return;
    const timer = setInterval(() => setCycle(n => n + 1), 30_000);
    return () => clearInterval(timer);
  }, [online, identity]);
  useEffect(() => {
    if (!online) return;
    const abort = new AbortController(); setPage({ key: identity });
    request<{ items: Entity[]; next_cursor?: string }>(`${base}/connectors?limit=24&sort=id`, { signal: abort.signal }).then(result => {
      if (abort.signal.aborted) return;
      if (!Array.isArray(result.items) || result.items.length > 24) throw new Error("Collector results are malformed.");
      setPage({ key: identity, rows: result.items.filter(row => row.kind === "telegraf" && row.state !== "disabled" && (row.collector_config as Definition)?.template === "host_linux"), more: !!result.next_cursor });
    }).catch((e: Error) => { if (!abort.signal.aborted) setPage({ key: identity, error: e.message }); });
    return () => abort.abort();
  }, [base, identity, refreshKey, retry, online]);
  const currentPage = page.key === identity ? page : undefined;
  const collector = selection.key === identity ? currentPage?.rows?.find(row => row.id === selection.id) : undefined;
  const key = JSON.stringify([identity, collector?.id, collector?.version, (collector?.collector_config as Definition)?.definition_hash, refreshKey, retry, cycle, online]);
  const [readings, setReadings] = useState<{ key: string; values: Value[] } | null>(null);
  useEffect(() => {
    if (!collector || !online) return;
    const abort = new AbortController(); setReadings(null);
    const definition = collector.collector_config as Definition;
    void Promise.all(metrics.map(async metric => {
      try {
        const reading = await request<Reading & { last_sample_at?: string }>(`${base}/connectors/${collector.id}/telemetry?${new URLSearchParams({ metric: metric.metric, window: "15m" })}`, { signal: abort.signal });
        if (!verifyReading(reading, collector, definition, { metric: metric.metric, window: "15m", start: "", end: "" }, base.split("/").at(-1) || "")) throw new Error("Metric scope or collector revision changed. Refresh the collector.");
        const value = infrastructureValue(reading, metric.key);
        const freshness = summaryFreshness(reading.as_of, Date.now());
        return { ...value, state: freshness === "current" ? value.state : freshness === "stale" ? "Query snapshot stale" : "Query clock unverified", sampleAt: reading.last_sample_at, asOf: reading.as_of };
      } catch (e) { return { state: "Unavailable", detail: (e as Error).message }; }
    })).then(values => { if (!abort.signal.aborted) setReadings({ key, values }); });
    return () => abort.abort();
  }, [key, base]);
  const current = readings?.key === key ? readings.values : undefined;
  return <section className="command-infrastructure command-domain" aria-label="Infrastructure utilization">
    <header><h2>Infrastructure overview</h2><button type="button" className="button subtle" onClick={() => onNavigate("infrastructure")}>All infrastructure readings</button></header>
    <div className="command-metric-toolbar"><label>Infrastructure collector<select aria-label="Infrastructure collector" value={collector?.id || ""} onChange={e => setSelection({ key: identity, id: e.target.value })}><option value="">Select a permitted Linux host</option>{currentPage?.rows?.map(row => <option key={row.id} value={row.id}>{row.name} · {row.site || "Workspace"}</option>)}</select></label><button type="button" className="button subtle" onClick={() => setRetry(n => n + 1)}>Refresh readings</button></div>
    {currentPage?.error ? <p className="error-banner" role="alert">Collector read failed: {currentPage.error}</p> : !online ? <p role="status">Telemetry reads paused while offline or hidden.</p> : !currentPage?.rows ? <p role="status">Reading permitted collectors…</p> : !currentPage.rows.length ? <p>No approved Linux host collectors on this page.{currentPage.more ? " More collectors are available in infrastructure readings." : " Configure collection to obtain utilization evidence."}</p> : <p className="measurement-copy">{collector ? `Selected host: ${collector.name}.` : "Select a host to read current utilization."} Values describe this host, with source freshness checked separately.</p>}
    <dl className="command-utilization">{metrics.map((metric, index) => {
      const value = current?.[index]; const measured = online && value?.state === "Measured";
      const tone = measured && value.value !== undefined ? value.value >= 90 ? "critical" : value.value >= 75 ? "warning" : "neutral" : "unknown";
      return <div key={metric.key} className={tone}><dt>{metric.label}</dt><dd>{measured && value?.value !== undefined ? `${metricNumber(value.value, "percent")}%` : "—"}</dd><dd className="command-utilization-detail"><span>{metric.detail}</span><small>{value?.state || (collector && online ? "Reading…" : "Awaiting host selection")}</small>{value?.at && <small>Evaluation {dateLabel(value.at, true)}</small>}{value?.sampleAt && <small>Source sample {dateLabel(value.sampleAt, true)}</small>}{value?.detail && <p role="alert">{value.detail}</p>}</dd></div>;
    })}<div className="unknown"><dt>Network utilization</dt><dd>—</dd><dd className="command-utilization-detail"><span>Percentage unavailable</span><small>Interface capacity is required to calculate utilization.</small><button type="button" className="command-text-link" onClick={() => onNavigate("metrics")}>Inspect network counters</button></dd></div><div className="unknown"><dt>Availability</dt><dd>—</dd><dd className="command-utilization-detail"><span>Measured interval unavailable</span><small>Current asset states and check coverage appear above.</small><button type="button" className="command-text-link" onClick={() => onNavigate("services")}>Assess service availability</button></dd></div></dl>
    <p className="measurement-copy">Latest evaluation in a 15-minute query. Stale, missing, ambiguous and failed readings remain unavailable. The 75% / 90% bands are magnitude guides; configured alert policies determine faults.</p>
  </section>;
}
