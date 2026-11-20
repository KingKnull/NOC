import { useEffect, useRef, useState } from "react";
import { boundedSearch } from "./consoleLocation";
import { RELATIVE_WINDOWS, boundsLabel, carryIntent, carryNotice, isRelativeWindow, recallIntent, rememberIntent, type RelativeWindow, type WindowIntent } from "./evidenceWindow";
import { validQueuePage, type QueuePage } from "./commandQueue";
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

// NOC-11: what a reading is *about* is separate from why it is being re-read.
// A scheduled poll or a manual refresh changes only the attempt, never the
// identity - so evidence already on screen, including open receipt disclosures,
// stays mounted and is revalidated in place instead of being torn down.
export function flowReadIdentity({ base, authorityKey, connector, query }: {
  base: string; authorityKey: string; connector: Entity; query: string;
}) {
  return JSON.stringify([base, authorityKey, connector.id, connector.version, connector.site, connector.collector_config, query]);
}

// Which claim the surface may make. A retained reading is never presented as
// current once its refresh has failed, and an unrelated identity shows nothing.
export function flowReadStatus(state: { hasValue: boolean; error?: string; refreshing: boolean }):
  "reading" | "current" | "refreshing" | "stale" | "unavailable" {
  if (state.hasValue) return state.error ? "stale" : state.refreshing ? "refreshing" : "current";
  return state.error ? "unavailable" : "reading";
}

export function FlowInvestigation({ connector, base, authorityKey, onAsset, checking = false, refreshKey = "", intent, onIntent }: {
  checking?: boolean; refreshKey?: string; connector: Entity; base: string; authorityKey: string;
  onAsset: (id: string) => void; intent?: WindowIntent | null; onIntent?: (next: WindowIntent) => void;
}) {
  // A carried window is applied only when this tool can express it; a mismatch
  // is surfaced by the caller instead of being substituted silently.
  const carried = carryIntent(intent ?? null, "flows", Date.now());
  const applied = carried.state === "applied" ? carried.intent : null;
  const [window, setWindow] = useState<RelativeWindow>(applied?.kind === "relative" ? applied.window : "1h"), [group, setGroup] = useState("source");
  const [draft, setDraft] = useState({ src: "", dst: "", dst_port: "", protocol: "", interface: "" });
  const [filters, setFilters] = useState(draft), [cycle, setCycle] = useState(0);
  const [result, setResult] = useState<{ identity: string; value?: FlowSnapshot; error?: string } | null>(null);
  const [refreshing, setRefreshing] = useState(false);
  const query = new URLSearchParams({ window, group, ...Object.fromEntries(Object.entries(filters).filter(([,v]) => v !== "")) }).toString();
  const identity = flowReadIdentity({ base, authorityKey, connector, query });
  const attempt = JSON.stringify([cycle, refreshKey, checking]);
  useEffect(() => {
    if (checking) return;
    const abort = new AbortController(); setRefreshing(true);
    request<FlowSnapshot>(`${base}/connectors/${connector.id}/flows?${query}`, { signal: abort.signal }).then((value) => {
      if (abort.signal.aborted) return;
      if (!flowSnapshotCurrent(value, connector, base) || value.group !== group || Object.entries(filters).some(([k,v]) => value.filters[k] !== v)) throw new Error("Flow evidence no longer matches this collector or filter. Refresh the integration.");
      setResult({ identity, value });
    }).catch((cause: Error) => {
      if (abort.signal.aborted) return;
      setResult((previous) => ({
        identity,
        // Keep the last reading only for the same authorized identity, and only
        // as labelled historical context - the error stays visible beside it.
        value: previous?.identity === identity ? previous.value : undefined,
        error: cause.message,
      }));
    }).finally(() => { if (!abort.signal.aborted) setRefreshing(false); });
    return () => abort.abort();
  }, [identity, attempt]);
  useEffect(() => {
    const timer = setInterval(() => {
      if (typeof document === "undefined" || document.visibilityState !== "hidden") {
        setCycle((v) => v + 1);
      }
    }, 30_000);
    return () => clearInterval(timer);
  }, [base, authorityKey, connector.id]);
  if (checking) return null;
  const value = result?.identity === identity ? result.value : undefined;
  const reading = value && flowSnapshotCurrent(value, connector, base) ? value : undefined;
  const status = flowReadStatus({ hasValue: !!reading, error: result?.identity === identity ? result.error : undefined, refreshing });
  return <section className="flow-investigation" aria-label="IPFIX traffic investigation">
    <header className="coverage-heading"><div><span className="eyebrow">Traffic investigation</span><h3>Who used the network</h3></div><button className="button" type="button" onClick={() => setCycle((v) => v + 1)}>Refresh flows</button></header>
    <form className="flow-filters" onSubmit={(e) => { e.preventDefault(); setFilters({ ...draft }); setCycle((v) => v + 1); }}>
      <label>Time range<select value={window} onChange={(e) => {
        const next = e.target.value;
        if (!isRelativeWindow(next)) return;
        setWindow(next);
        // Report the operator's choice so leaving and returning keeps it.
        onIntent?.({ kind: "relative", window: next });
      }}>{(RELATIVE_WINDOWS as readonly string[]).map((v) => <option key={v}>{v}</option>)}</select></label>
      <p className="measurement-copy">{boundsLabel({ kind: "relative", window }, Date.now())}</p>
      <label>Group by<select value={group} onChange={(e) => setGroup(e.target.value)}>{Object.entries(groups).map(([v,label]) => <option value={v} key={v}>{label}</option>)}</select></label>
      {Object.entries({ src: "Source IP", dst: "Destination IP", dst_port: "Destination port", interface: "Ingress interface" }).map(([k,label]) => <label key={k}>{label}<input dir="ltr" value={draft[k as keyof typeof draft]} maxLength={64} onChange={(e) => setDraft((v) => ({ ...v, [k]: e.target.value.trim() }))} /></label>)}
      <label>Protocol<select value={draft.protocol} onChange={(e) => setDraft((v) => ({ ...v, protocol: e.target.value }))}><option value="">All supported</option>{["tcp","udp","icmp","ipv6-icmp"].map((v) => <option key={v}>{v}</option>)}</select></label>
      <button className="button" type="submit">Apply filters</button>
    </form>
    {status === "unavailable" ? <p role="alert">Flow evidence unavailable: {result?.error}</p> : <>
      {status === "reading" && <p role="status">Reading scoped flow records…</p>}
      {status === "refreshing" && <p role="status">Refreshing scoped flow records… Last reading retained below.</p>}
      {status === "stale" && <p role="alert">Refresh failed: {result?.error} The reading below is the last successful one for these filters and is not current.</p>}
      {reading && <><FlowEvidenceView snapshot={reading} /><button className="button" type="button" onClick={() => onAsset(reading.asset_id)}>Open exporter asset</button></>}
    </>}
  </section>;
}

export function FlowWorkspace({ base, authorityKey, sites, refreshKey, onAsset, onOpenCollectors, windows: shared }: {
  base: string; authorityKey: string; sites: string[]; refreshKey: string;
  onAsset: (id: string) => void; onOpenCollectors: () => void;
  windows?: Map<string, WindowIntent>;
}) {
  const workspaceScope = authorityKey;
  const [search, setSearch] = useState("");
  const [trail, setTrail] = useState([""]);
  const [selectedId, setSelectedId] = useState("");
  const [retry, setRetry] = useState(0);
  const [result, setResult] = useState<{ key: string; page?: QueuePage; error?: string } | null>(null);
  // NOC-10: window intent is held in memory, keyed by authorized workspace and
  // tool, and is never written to the URL - a shared link must not restore
  // another operator's evidence window as though it were their own.
  const local = useRef(new Map<string, WindowIntent>());
  const windows = shared ? { current: shared } : local;
  const [intent, setIntent] = useState<WindowIntent | null>(() => recallIntent(windows.current, "flows", workspaceScope));
  const carried = carryIntent(intent ?? null, "flows", Date.now());
  const cursor = trail[trail.length - 1];
  const url = `${base}/connectors?${new URLSearchParams({ q: search, sort: "id", limit: "100", cursor })}`;
  const key = JSON.stringify([authorityKey, url, refreshKey, retry]);
  useEffect(() => {
    const abort = new AbortController();
    const timer = setTimeout(() => {
      request<QueuePage>(url, { signal: abort.signal }).then(page => {
        if (abort.signal.aborted) return;
        if (!validQueuePage(page) || page.items.length > 100 || page.items.some(row => !row.id || typeof row.kind !== "string")) {
          throw new Error("Invalid connector inventory response.");
        }
        setResult({ key, page });
      }).catch((cause: Error) => { if (!abort.signal.aborted) setResult({ key, error: cause.message }); });
    }, 150);
    return () => { clearTimeout(timer); abort.abort(); };
  }, [key, url]);
  const current = result?.key === key ? result : null;
  const scopeMismatch = sites.length > 0 && result?.page?.items.some(row => !sites.includes(row.site || ""));
  const error = scopeMismatch ? "Connector inventory does not match your permitted sites." : current?.error;
  const page = error ? undefined : current?.page;
  // Keep compatible form intent mounted during a workspace recheck. The
  // workbench renders nothing and makes no requests until its page is current.
  const exporters = (!error && result?.page?.items.filter(row => row.kind === "telegraf" &&
    (row.collector_config as { template?: string } | undefined)?.template === "flow_ipfix")) || [];
  const workbench = exporters.find(row => row.id === selectedId) || exporters[0];
  const active = page && workbench;
  function changePage(next: string[]) {
    setResult(null); setSelectedId(""); setTrail(next);
  }
  return <section className="metrics-page" aria-label="Flow analytics workspace">
    <div className="metric-collector-picker">
      <label>Search permitted connectors<input type="search" maxLength={256} value={search} onChange={event => {
        const next = boundedSearch(event.target.value);
        if (next !== search) { setSearch(next); changePage([""]); }
      }} /></label>
      {active && <label>Flow exporter collector<select value={active.id} onChange={event => setSelectedId(event.target.value)}>
        {exporters.map(row => <option key={row.id} value={row.id}>{row.name || row.id} · {row.site || "Workspace"} · {row.state || "State unknown"}</option>)}
      </select></label>}
      {error ? <p role="alert">Exporter lookup unavailable: {error} <button className="button" type="button" onClick={() => setRetry(n => n + 1)}>Retry exporter lookup</button></p>
        : <p role="status">{!page ? "Reading permitted connectors…" : active ? `Page ${trail.length} · ${exporters.length} IPFIX exporters on this page.`
          : !cursor && !page.next_cursor ? "No IPFIX exporters match this permitted connector search."
          : `No IPFIX exporters on connector page ${trail.length}.`}{page?.next_cursor && " More connectors are available."}</p>}
      <div className="log-actions">
        <button className="button" type="button" disabled={trail.length === 1} onClick={() => changePage(trail.slice(0, -1))}>Previous connector page</button>
        <button className="button" type="button" disabled={!page?.next_cursor} onClick={() => { if (page?.next_cursor) changePage([...trail, page.next_cursor]); }}>Next connector page</button>
        {page && <button className="button secondary" type="button" onClick={onOpenCollectors}>Manage collectors</button>}
      </div>
    </div>
    {carryNotice(intent, "flows") && <p className="measurement-copy" role="status">{carryNotice(intent, "flows")}</p>}
    {carried.state === "unsupported" && <p className="measurement-copy" role="status">
      This interval was carried from another tool but cannot be applied here — {carried.detail} Choose a supported range above; no window has been changed for you.
    </p>}
    {workbench && <FlowInvestigation key={`${workbench.id}:${workbench.version}`} checking={!active} refreshKey={refreshKey} connector={workbench} base={base} authorityKey={authorityKey} onAsset={onAsset}
      intent={intent} onIntent={(next) => { rememberIntent(windows.current, "flows", workspaceScope, next); setIntent(next); }} />}
  </section>;
}
