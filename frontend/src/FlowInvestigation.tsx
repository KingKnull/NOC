import { useEffect, useState } from "react";
import { dateLabel, request, type Entity } from "./api";

type FlowRecord = Record<string, string> & { normalization_version: number };
type Talker = { key: string; bytes: string; packets: string; records: number };
export type FlowSnapshot = {
  workspace_id: string; connector_id: string; asset_id: string; site: string; definition_hash: string;
  as_of: string; from: string; to: string; group: string; filters: Record<string, string>;
  bytes: string; packets: string; records: number; items: FlowRecord[]; top_talkers: Talker[];
  groups_total: number; more_available: boolean; retained_records: number; record_limit: number;
  visibility: string; sampling_status: string; measurement_note: string;
  baseline?: { cohort_protocol: string; cohort_destination_port: string; comparison: { state: string; history_records: number; median_bytes?: string; p95_bytes?: string; latest_bytes?: string; above_p95: boolean; measurement_note: string } };
};
const counter = (value: unknown): value is string => typeof value === "string" && /^(0|[1-9][0-9]{0,31})$/.test(value);
const groups = { source: "Source address", destination: "Destination address", destination_port: "Destination port", conversation: "Conversation" };
const clock = (value: unknown) => typeof value === "string" && Number.isFinite(Date.parse(value));
export function baselineWellFormed(v: unknown): v is NonNullable<FlowSnapshot["baseline"]> {
  if (!v || typeof v !== "object") return false;
  const b = v as NonNullable<FlowSnapshot["baseline"]>, c = b.comparison;
  return typeof b.cohort_protocol === "string" && typeof b.cohort_destination_port === "string" && !!c && ["insufficient_history", "sampling_unknown", "invalid_history", "observed_comparison"].includes(c.state) && Number.isInteger(c.history_records) && c.history_records >= 0 && c.history_records <= 5000 && typeof c.above_p95 === "boolean" && typeof c.measurement_note === "string" && (c.state !== "observed_comparison" || [c.median_bytes, c.p95_bytes, c.latest_bytes].every(counter));
}
export function BaselineEvidence({ baseline: b }: { baseline: NonNullable<FlowSnapshot["baseline"]> }) {
  if (!baselineWellFormed(b)) return <p role="alert">Baseline evidence is malformed.</p>;
  return <div className="network-sensor"><h4>Observed record-size baseline</h4><p>{b.cohort_protocol || "No cohort"} / destination port {b.cohort_destination_port || "unknown"} · {b.comparison.history_records} earlier records · {b.comparison.state.replaceAll("_", " ")}</p>{b.comparison.state === "observed_comparison" && <p>Median {b.comparison.median_bytes} bytes · P95 {b.comparison.p95_bytes} bytes · latest {b.comparison.latest_bytes} bytes{b.comparison.above_p95 && " · above the observed P95"}</p>}<p className="measurement-copy">{b.comparison.measurement_note}</p></div>;
}
export function flowSnapshotWellFormed(value: unknown): value is FlowSnapshot {
  if (!value || typeof value !== "object") return false;
  const s = value as FlowSnapshot;
  return [s.workspace_id, s.connector_id, s.asset_id, s.site, s.definition_hash, s.measurement_note].every((v) => typeof v === "string") &&
    [s.as_of, s.from, s.to].every(clock) && [s.bytes, s.packets].every(counter) &&
    [s.records, s.groups_total, s.retained_records, s.record_limit].every((v) => Number.isInteger(v) && v >= 0 && v <= 5000) &&
    s.record_limit === 5000 && s.records <= s.retained_records && s.groups_total <= s.records &&
    typeof s.more_available === "boolean" && (s.baseline === undefined || baselineWellFormed(s.baseline)) && Object.hasOwn(groups, s.group) &&
    ["not_observed", "current_records", "stale_records"].includes(s.visibility) && ["unknown", "unsampled"].includes(s.sampling_status) &&
    !!s.filters && ["src", "dst", "dst_port", "protocol", "interface"].every((key) => typeof s.filters[key] === "string") &&
    Array.isArray(s.top_talkers) && s.top_talkers.length <= 50 && s.top_talkers.every((g) => !!g && typeof g.key === "string" && counter(g.bytes) && counter(g.packets) && Number.isInteger(g.records) && g.records > 0 && g.records <= s.records) &&
    Array.isArray(s.items) && s.items.length <= 50 && s.items.every((r) => !!r && r.normalization_version === 1 &&
      ["record_key", "src", "dst", "protocol", "exporter_ip", "receipt_id", "sample_sha256"].every((k) => typeof r[k] === "string") &&
      ["src_port", "dst_port", "in_bytes", "in_packets", "flow_start_ms", "flow_end_ms", "observation_domain_id", "template_id", "in_snmp", "out_snmp", "flow_id"].every((k) => counter(r[k])) &&
      [r.flow_start_ms, r.flow_end_ms].every((v) => BigInt(v) > 0n && BigInt(v) <= 8640000000000000n) && clock(r.observed_at) && clock(r.received_at) && r.workspace_id === s.workspace_id && r.connector_id === s.connector_id && r.asset_id === s.asset_id && r.site === s.site && r.definition_hash === s.definition_hash);
}
export function flowSnapshotCurrent(value: unknown, connector: Entity, base: string): value is FlowSnapshot {
  const d = connector.collector_config as { template?: string; asset_id?: string; definition_hash?: string } | undefined;
  return flowSnapshotWellFormed(value) && value.workspace_id === base.split("/").at(-1) && value.connector_id === connector.id &&
    value.asset_id === d?.asset_id && value.site === connector.site && value.definition_hash === d?.definition_hash && d?.template === "flow_ipfix";
}
import { formatBytes } from "./operationalFormatting";

const exact = (value: string) => BigInt(value).toLocaleString("en-US");
const humanBytes = (value: string) => {
  const n = BigInt(value);
  if (n < 1024n) return "";
  const asNum = Number(n);
  return Number.isFinite(asNum) ? formatBytes(asNum) : "";
};
const visibility = { current_records: "Recent records received", stale_records: "Latest records are stale", not_observed: "No flow records observed" };
const percent = (part: string, total: string) => BigInt(total) === 0n ? 0 : Number(BigInt(part) * 10000n / BigInt(total)) / 100;

// ATLAS investigation style: graphite surfaces, tabular exact counters, cyan
// proportional traffic rail, amber visibility notes. Ranked rows precede raw
// evidence, responsive details preserve receipt provenance, no decorative motion.
export function FlowEvidenceView({ snapshot }: { snapshot: FlowSnapshot }) {
  if (!flowSnapshotWellFormed(snapshot)) return <p role="alert">Flow evidence is malformed. Refresh the integration.</p>;
  const scaledTotal = humanBytes(snapshot.bytes);
  return <div className="flow-evidence">
    <p className="flow-visibility" role="status">{visibility[snapshot.visibility as keyof typeof visibility]} · {snapshot.sampling_status === "unknown" ? "Sampling unknown" : "Declared unsampled"}</p>
    <dl className="flow-totals"><div><dt>Reported bytes</dt><dd>{scaledTotal ? <>{scaledTotal}<small>{exact(snapshot.bytes)} B</small></> : exact(snapshot.bytes)}</dd></div><div><dt>Reported packets</dt><dd>{exact(snapshot.packets)}</dd></div><div><dt>Flow records</dt><dd>{snapshot.records.toLocaleString("en-US")}</dd></div></dl>
    <p className="measurement-copy">Records ending between <bdi className="technical-value" dir="ltr">{dateLabel(snapshot.from, true)}</bdi> and <bdi className="technical-value" dir="ltr">{dateLabel(snapshot.to, true)}</bdi> · {snapshot.site}</p>
    {snapshot.records === 0 ? <p>No records match this time range and filter. This does not establish zero traffic.</p> : <>
      <h4>Top talkers · {groups[snapshot.group as keyof typeof groups]}</h4>
      <ol className="flow-talkers">{snapshot.top_talkers.map((g, index) => { const scaled = humanBytes(g.bytes); return <li key={g.key}>
        <span className="flow-rank">{String(index + 1).padStart(2, "0")}</span><div><bdi className="technical-value" dir="ltr">{g.key}</bdi><span className="flow-rail" aria-hidden="true"><span style={{ width: `${percent(g.bytes, snapshot.bytes)}%` }} /></span></div>
        <span className="flow-talker-total">{scaled ? `${scaled} (${exact(g.bytes)} bytes)` : `${exact(g.bytes)} bytes`}<small>{g.records} records · {percent(g.bytes, snapshot.bytes).toFixed(2)}%</small></span>
      </li>; })}</ol>
      <details className="flow-receipts"><summary>Inspect retained records and receipts</summary><ul>{snapshot.items.map((r) => <li key={r.record_key}>
        <p><bdi className="technical-value" dir="ltr">{r.src}:{r.src_port} → {r.dst}:{r.dst_port} / {r.protocol}</bdi></p>
        <p>{humanBytes(r.in_bytes) ? `${humanBytes(r.in_bytes)} (${exact(r.in_bytes)} reported bytes)` : `${exact(r.in_bytes)} reported bytes`} · {exact(r.in_packets)} reported packets · ingress interface {r.in_snmp} / egress {r.out_snmp}</p>
        <p>Exporter <bdi className="technical-value" dir="ltr">{r.exporter_ip}</bdi> · declared domain {r.observation_domain_id} / template {r.template_id} · flow ID {r.flow_id}</p>
        <p>Flow ended <bdi className="technical-value" dir="ltr">{dateLabel(new Date(Number(r.flow_end_ms)).toISOString(), true)}</bdi> · decoded <bdi className="technical-value" dir="ltr">{dateLabel(r.observed_at, true)}</bdi> · received <bdi className="technical-value" dir="ltr">{dateLabel(r.received_at, true)}</bdi></p>
        <p>Receipt <code>{r.receipt_id}</code> · fingerprint <code>{r.sample_sha256}</code></p>
      </li>)}</ul></details>
    </>}
    {snapshot.more_available && <p role="status">Showing up to 50 ranked groups and 50 recent records. Totals include all {snapshot.records} matching records and {snapshot.groups_total} groups.</p>}
    <p className="measurement-copy">{snapshot.measurement_note}</p>
    {snapshot.baseline && <BaselineEvidence baseline={snapshot.baseline} />}
    <p className="measurement-copy">{snapshot.retained_records} / {snapshot.record_limit} retained pilot records. Collection stops accepting new records when this budget is full. Snapshot <bdi className="technical-value" dir="ltr">{dateLabel(snapshot.as_of, true)}</bdi>.</p>
  </div>;
}

export function FlowInvestigation({ connector, base, authorityKey, onAsset }: { connector: Entity; base: string; authorityKey: string; onAsset: (id: string) => void }) {
  const [window, setWindow] = useState("1h"), [group, setGroup] = useState("source");
  const [draft, setDraft] = useState({ src: "", dst: "", dst_port: "", protocol: "", interface: "" });
  const [filters, setFilters] = useState(draft), [cycle, setCycle] = useState(0);
  const [loaded, setLoaded] = useState<{ key: string; value: FlowSnapshot } | null>(null);
  const [error, setError] = useState<{ key: string; message: string } | null>(null);
  const query = new URLSearchParams({ window, group, ...Object.fromEntries(Object.entries(filters).filter(([,v]) => v !== "")) }).toString();
  const key = JSON.stringify([base, authorityKey, connector.id, connector.version, connector.site, connector.collector_config, query, cycle]);
  useEffect(() => {
    const abort = new AbortController(); setLoaded(null); setError(null);
    request<FlowSnapshot>(`${base}/connectors/${connector.id}/flows?${query}`, { signal: abort.signal }).then((value) => {
      if (abort.signal.aborted) return;
      if (!flowSnapshotCurrent(value, connector, base) || value.group !== group || Object.entries(filters).some(([k,v]) => value.filters[k] !== v)) throw new Error("Flow evidence no longer matches this collector or filter. Refresh the integration.");
      setLoaded({ key, value });
    }).catch((cause: Error) => { if (!abort.signal.aborted) setError({ key, message: cause.message }); });
    return () => abort.abort();
  }, [key]);
  useEffect(() => {
    const timer = setInterval(() => {
      if (typeof document === "undefined" || document.visibilityState !== "hidden") {
        setCycle((v) => v + 1);
      }
    }, 30_000);
    return () => clearInterval(timer);
  }, [base, authorityKey, connector.id]);
  return <section className="flow-investigation" aria-label="IPFIX traffic investigation">
    <header className="coverage-heading"><div><span className="eyebrow">Traffic investigation</span><h3>Who used the network</h3></div><button className="button" type="button" onClick={() => setCycle((v) => v + 1)}>Refresh flows</button></header>
    <form className="flow-filters" onSubmit={(e) => { e.preventDefault(); setFilters({ ...draft }); setCycle((v) => v + 1); }}>
      <label>Time range<select value={window} onChange={(e) => setWindow(e.target.value)}>{["15m","1h","6h","24h"].map((v) => <option key={v}>{v}</option>)}</select></label>
      <label>Group by<select value={group} onChange={(e) => setGroup(e.target.value)}>{Object.entries(groups).map(([v,label]) => <option value={v} key={v}>{label}</option>)}</select></label>
      {Object.entries({ src: "Source IP", dst: "Destination IP", dst_port: "Destination port", interface: "Ingress interface" }).map(([k,label]) => <label key={k}>{label}<input dir="ltr" value={draft[k as keyof typeof draft]} maxLength={64} onChange={(e) => setDraft((v) => ({ ...v, [k]: e.target.value.trim() }))} /></label>)}
      <label>Protocol<select value={draft.protocol} onChange={(e) => setDraft((v) => ({ ...v, protocol: e.target.value }))}><option value="">All supported</option>{["tcp","udp","icmp","ipv6-icmp"].map((v) => <option key={v}>{v}</option>)}</select></label>
      <button className="button" type="submit">Apply filters</button>
    </form>
    {error?.key === key ? <p role="alert">Flow evidence unavailable: {error.message}</p> : loaded?.key === key ? <><FlowEvidenceView snapshot={loaded.value} /><button className="button" type="button" onClick={() => onAsset(loaded.value.asset_id)}>Open exporter asset</button></> : <p role="status">Reading scoped flow records…</p>}
  </section>;
}

export function FlowWorkspace({
  base,
  authorityKey,
  connectors,
  onAsset,
  onOpenCollectors,
}: {
  base: string;
  authorityKey: string;
  connectors: Entity[];
  onAsset: (id: string) => void;
  onOpenCollectors: () => void;
}) {
  const exporters = connectors.filter(
    (c) => (c.collector_config as { template?: string } | undefined)?.template === "flow_ipfix",
  );
  const [selectedId, setSelectedId] = useState(() => exporters[0]?.id || "");
  const active = exporters.find((c) => c.id === selectedId) || exporters[0] || null;
  if (!active) {
    return (
      <section className="operational-panel" aria-label="Flow analytics workspace">
        <h2>No IPFIX flow collectors configured</h2>
        <p className="measurement-copy">
          Enroll a Telegraf collector with the IPFIX flow template and obtain independent approval to inspect top talkers, protocol volumes, and retained flow receipts here.
        </p>
        <div className="log-actions">
          <button type="button" className="button primary" onClick={onOpenCollectors}>
            Open collectors and enrollment
          </button>
        </div>
      </section>
    );
  }
  return (
    <section className="metrics-page" aria-label="Flow analytics workspace">
      <div className="metric-collector-picker">
        <label>
          Flow exporter collector
          <select value={active.id} onChange={(e) => setSelectedId(e.target.value)}>
            {exporters.map((item) => (
              <option key={item.id} value={item.id}>
                {String(item.name || item.id)} · {String(item.site || "Workspace")} · {String(item.state || "active")}
              </option>
            ))}
          </select>
        </label>
        <div className="log-actions">
          <button type="button" className="button secondary" onClick={onOpenCollectors}>
            Manage collectors ({exporters.length})
          </button>
        </div>
      </div>
      <FlowInvestigation
        key={`${active.id}:${active.version}`}
        connector={active}
        base={base}
        authorityKey={authorityKey}
        onAsset={onAsset}
      />
    </section>
  );
}

