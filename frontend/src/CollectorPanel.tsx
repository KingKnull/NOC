import { useEffect, useState } from "react";
import { copyText, dateLabel, request, type Collection, type Entity } from "./api";
import { Icon } from "./icons";

import { CollectorMetricExplorer } from "./MetricExplorer";
import { MetricConditions } from "./MetricConditions";
import { CollectorReplayPanel } from "./CollectorReplayPanel";
import { AdmissionCapacityPanel } from "./AdmissionCapacityPanel";
import { CollectorRepairPanel } from "./CollectorRepairPanel";
import { ServiceDiagnosticsPanel } from "./ServiceDiagnostics";
import { FlowInvestigation } from "./FlowInvestigation";
import { CollectorRequestGate, collectorResponseCurrent, type CollectorTicket, type SampleFreshness } from "./collectorEvidence";

type Definition = { template: string; asset_id: string; source_asset_id: string; definition_hash: string; revision: number; max_age_seconds: number; buffer_mode?: "memory" | "disk"; buffer_evidence?: string; settings: Record<string, string> };
type Series = { metric: Record<string, string>; values: [number, string][] };
type Telemetry = { connector_id: string; asset_id: string; definition_hash: string; revision: number; as_of: string; sample_freshness: SampleFreshness; heartbeat_status: string; last_seen: string; last_sample_at: string; last_sample_count: number; max_age_seconds: number; store_configured: boolean; series?: { data: { result: Series[] } } };
type Bound<T> = { ticket: CollectorTicket; value: T };
const templates = {
  flow_ipfix: { label: "IPFIX traffic · isolated pilot", fields: ["listen_ip", "port", "exporter_ip", "observation_domain_id", "template_id", "sampling_status"] },
  host_linux: { label: "Linux host", fields: [] },
  vsphere: { label: "VMware vSphere", fields: ["endpoint"] },
  snmp_v3: { label: "Firewall / device over SNMPv3", fields: ["address", "username"] },
  probe_http: { label: "HTTP probe", fields: ["url"] },
  probe_tcp: { label: "TCP probe", fields: ["address", "port"] },
  probe_service: { label: "Service diagnosis · DNS / TCP / TLS / HTTPS", fields: ["url", "resolver", "record_type", "expected_http_status", "certificate_warning_days", "tls_trust"] },
};

export function CollectorSampleEvidence({ freshness, asOf }: { freshness: SampleFreshness; asOf: string }) {
  const label = { not_observed: "No accepted source sample", current: "Newest accepted source sample is within its freshness budget", stale: "Newest accepted source sample is stale", before_configuration: "Latest sample is outside the current approved collection context", configuration_unverified: "Accepted sample configuration is unverified", clock_unverified: "Source sample clock is unverified" }[freshness.status];
  return <div className="context-note" role="status"><strong>{label}</strong>
    <p>Age at snapshot: {freshness.age_seconds === null ? "Unverified" : `${freshness.age_seconds.toFixed(1)}s`} · freshness budget {freshness.freshness_budget_seconds}s.</p>
    <p>Local queued-sample age: unverified. The newest accepted sample does not reveal the oldest buffered sample.</p>
    <p className="measurement-copy">Snapshot: <bdi className="technical-value" dir="ltr">{dateLabel(asOf, true)}</bdi>. These observations do not verify device or service health.</p>
  </div>;
}

type CollectorPanelProps = {
  connector: Entity; assets: Entity[]; base: string; canEngineer: boolean; canApprove: boolean; busy: boolean;
  actorId: string; authorityKey: string; csrf: string; wholeWorkspace: boolean; onOpen: (kind: Collection, id: string) => void;
  onAction: (entity: Entity, action: string, body?: unknown) => Promise<boolean>;
};

export function CollectorPanel(props: CollectorPanelProps) {
  const active = props.connector.collector_config as Definition | undefined;
  const key = JSON.stringify([props.base, props.connector.id, props.connector.site, active?.definition_hash, active?.asset_id, active?.revision, props.actorId, props.authorityKey]);
  return <CollectorPanelContent key={key} {...props} />;
}

function CollectorPanelContent({ connector, assets, base, canEngineer, canApprove, busy, onAction, actorId, authorityKey, csrf, wholeWorkspace, onOpen }: CollectorPanelProps) {
  const active = connector.collector_config as Definition | undefined;
  const candidate = connector.collector_candidate as Definition | undefined;
  const [template, setTemplate] = useState<keyof typeof templates>((active?.template as keyof typeof templates) || "host_linux");
  const [settings, setSettings] = useState<Record<string, string>>(active?.settings || {});
  const [assetId, setAssetId] = useState(active?.asset_id || "");
  const [age, setAge] = useState(active?.max_age_seconds || 180);
  const [bufferMode, setBufferMode] = useState<"memory" | "disk">(active?.buffer_mode || "memory");
  const [bufferEvidence, setBufferEvidence] = useState(active?.buffer_evidence || "");
  const [reason, setReason] = useState("");
  const [gate] = useState(() => new CollectorRequestGate());
  const contextKey = JSON.stringify([base, connector.id, connector.site, active?.definition_hash, active?.asset_id, active?.revision, actorId, authorityKey]);
  gate.setContext(contextKey);
  const [telemetryResult, setTelemetry] = useState<Bound<Telemetry> | null>(null);
  const [errorResult, setError] = useState<Bound<string> | null>(null);
  const [configResult, setConfig] = useState<Bound<string> | null>(null);
  const [copiedConfig, setCopiedConfig] = useState(false);
  const [refresh, setRefresh] = useState(0);
  const endpoint = `${base}/connectors/${connector.id}`;
  const telemetry = telemetryResult && gate.current(telemetryResult.ticket) ? telemetryResult.value : null;
  const error = errorResult && gate.current(errorResult.ticket) ? errorResult.value : "";
  const config = configResult && gate.current(configResult.ticket) ? configResult.value : "";
  useEffect(() => { gate.setContext(contextKey); return () => { gate.setContext(""); }; }, [gate, contextKey]);
  useEffect(() => {
    setConfig(null);
  }, [active?.definition_hash]);
  useEffect(() => {
    if (!active) return;
    const abort = new AbortController();
    const ticket = gate.begin("telemetry");
    setTelemetry(null);
    request<Telemetry>(`${endpoint}/telemetry`, { signal: abort.signal }).then((value) => {
      if (!gate.current(ticket) || abort.signal.aborted) return;
      if (!collectorResponseCurrent(value, connector, active)) throw new Error("Collector response could not be verified. Refresh the current collector.");
      setTelemetry({ ticket, value });
    }).catch((cause: Error) => { if (gate.current(ticket) && !abort.signal.aborted) setError({ ticket, value: cause.message }); });
    return () => { abort.abort(); gate.invalidate("telemetry"); };
  }, [endpoint, connector.version, refresh, active?.definition_hash, actorId, authorityKey, contextKey]);
  const available = assets.filter((asset) => asset.connector_id === connector.id && asset.site === connector.site);
  return <section className="coverage-panel" aria-label="Telegraf collector enrollment">
    <div className="coverage-heading"><h3>Telegraf collector</h3><button className="button" onClick={() => { gate.invalidate("telemetry"); setTelemetry(null); setError(null); setRefresh((n) => n + 1); }}>Refresh heartbeat</button></div>
    {error && <p role="alert">{error}</p>}
    {active && !telemetry && <p role="status">Current collector evidence has not been verified.</p>}
    {telemetry && <>
      <p className="coverage-total"><strong>{telemetry.heartbeat_status.replaceAll("_", " ")}</strong> · heartbeat budget {telemetry.max_age_seconds}s</p>
      <p className="measurement-copy">Last heartbeat: <bdi className="technical-value" dir="ltr">{dateLabel(telemetry.last_seen, true)}</bdi> · last source sample: <bdi className="technical-value" dir="ltr">{dateLabel(telemetry.last_sample_at, true)}</bdi> · {telemetry.last_sample_count} samples in the latest batch.</p>
      <CollectorSampleEvidence freshness={telemetry.sample_freshness} asOf={telemetry.as_of} />
      {!telemetry.store_configured && <p role="status">Commission the local time-series store before starting collection.</p>}
    </>}
    {active && <p className="measurement-copy">Approved {templates[active.template as keyof typeof templates]?.label || active.template} configuration · revision {active.revision}. Missing heartbeats and samples raise warnings after 60 seconds beyond the freshness budget, with a 600-second commissioning grace.</p>}
    {active && <p className="measurement-copy">Unsent samples: {active.buffer_mode === "disk" ? "stored on disk for restart recovery; keep reserved storage monitored and drain before configuration changes." : "held in memory; a restart can lose the pending backlog."}</p>}
    <CollectorRepairPanel connector={connector} base={base} actorId={actorId} canEngineer={canEngineer} canApprove={canApprove} busy={busy} onAction={onAction} />
    {candidate && <div className="context-note"><strong>Configuration awaiting independent approval</strong><p>Monitored asset: {available.find((asset) => asset.id === candidate.asset_id)?.name || candidate.asset_id} · {candidate.source_asset_id}</p><p>{templates[candidate.template as keyof typeof templates]?.label} · revision {candidate.revision} · heartbeat budget {candidate.max_age_seconds}s · {candidate.buffer_mode === "disk" ? "disk buffering" : "memory buffering"}</p><pre>{JSON.stringify(candidate.settings, null, 2)}</pre>{candidate.buffer_mode === "disk" && <p>Storage and restart evidence: {candidate.buffer_evidence}</p>}{canApprove && <button className="button primary" disabled={busy} onClick={() => onAction(connector, "collector-approve")}>Approve enrollment and monitoring</button>}</div>}
    {canEngineer && <details open={!active && !candidate}><summary>{active ? "Propose configuration revision" : "Enroll collector"}</summary>
      {!available.length && <p className="measurement-copy">Add an asset first and select this integration as its monitoring source. Use the same site for both records.</p>}
      <form className="coverage-form" onSubmit={async (event) => {
        event.preventDefault();
        if (await onAction(connector, "collector-propose", { template, asset_id: assetId || active?.asset_id || "", settings_json: JSON.stringify(settings), max_age_seconds: String(age), buffer_mode: bufferMode, buffer_evidence: bufferMode === "disk" ? bufferEvidence : "", reason })) { setReason(""); setConfig(null); }
      }}>
        <label>Monitored asset<select required disabled={!!active} value={active?.asset_id || assetId} onChange={(event) => setAssetId(event.target.value)}><option value="">Choose an asset</option>{available.map((asset) => <option key={asset.id} value={asset.id}>{asset.name}</option>)}</select></label>
        <label>Collection template<select value={template} onChange={(event) => { setTemplate(event.target.value as keyof typeof templates); setSettings(event.target.value === "probe_service" ? { record_type: "A", expected_http_status: "200", certificate_warning_days: "30", tls_trust: "system" } : event.target.value === "flow_ipfix" ? { listen_ip: "127.0.0.1", port: "2055", exporter_ip: "127.0.0.1", observation_domain_id: "42", template_id: "256", sampling_status: "unknown" } : {}); }}>{Object.entries(templates).map(([id, entry]) => <option value={id} key={id}>{entry.label}</option>)}</select></label>
        {templates[template].fields.map((field) => <label key={field}>{({ endpoint: "vCenter HTTPS SDK endpoint", address: "Target IP address", username: "SNMPv3 user", url: template === "probe_service" ? "Service HTTPS URL" : "Probe URL", port: template === "flow_ipfix" ? "UDP listen port" : "TCP port", listen_ip: "Collector listen IP", exporter_ip: "Allowed exporter IP", observation_domain_id: "Declared observation domain", template_id: "Declared template ID", sampling_status: "Sampling declaration", resolver: "Selected DNS resolver · IP address", record_type: "DNS record type", expected_http_status: "Expected HTTP status", certificate_warning_days: "Certificate expiry warning · days", tls_trust: "Certificate trust" } as Record<string, string>)[field]}{field === "record_type" || field === "tls_trust" || field === "sampling_status" ? <select required value={settings[field] || ""} onChange={(event) => setSettings((old) => ({ ...old, [field]: event.target.value }))}><option value="">Choose a value</option>{(field === "record_type" ? [["A", "A · IPv4"], ["AAAA", "AAAA · IPv6"]] : field === "sampling_status" ? [["unknown", "Unknown"], ["unsampled", "Declared unsampled"]] : [["system", "Collector system trust"], ["local", "Managed service CA bundle"]]).map(([value, label]) => <option value={value} key={value}>{label}</option>)}</select> : <input data-technical dir="ltr" required value={settings[field] || ""} onChange={(event) => setSettings((old) => ({ ...old, [field]: event.target.value }))} maxLength={field === "url" && template === "probe_service" ? 256 : 512} />}</label>)}
        {template === "probe_service" && <p className="measurement-copy">These independent probes inspect one HTTPS service and its selected DNS resolver. NOERROR does not verify the returned address. Approve numeric rules separately to alert on failures and expiry. {settings.tls_trust === "local" && "Install the managed CA bundle on the collector before starting collection."}</p>}
        {template === "flow_ipfix" && <><label>Observed asset IDs · optional comma-separated same-site UUIDs<input data-technical dir="ltr" value={settings.observed_asset_ids || ""} onChange={(e) => setSettings((old) => ({ ...old, observed_asset_ids: e.target.value }))} maxLength={600} /></label>{assets.some((a) => a.site === connector.site) && <label>Add permitted site asset<select value="" onChange={(e) => { const picked = e.target.value; if (!picked) return; setSettings((old) => { const current = (old.observed_asset_ids || "").split(",").map((s) => s.trim()).filter(Boolean); return current.includes(picked) ? old : { ...old, observed_asset_ids: [...current, picked].join(",") }; }); }}><option value="">Select asset to append…</option>{assets.filter((a) => a.site === connector.site).map((a) => <option key={a.id} value={a.id}>{String(a.name || a.id)} ({a.id.slice(0, 8)})</option>)}</select></label>}</>}
        {template === "flow_ipfix" && <p className="measurement-copy">Use an isolated exporter with delta counters, flow IDs, millisecond clocks and declared domain/template fields. No automatic sampling scaling. The pilot retains at most 5,000 records per collector; UDP loss and header sequence completeness are unverified.</p>}
        <label>Heartbeat freshness · seconds<input type="number" required min={120} max={86400} value={age} onChange={(event) => setAge(Number(event.target.value))} /></label>
        <label>Unsent sample storage<select value={bufferMode} onChange={(event) => setBufferMode(event.target.value as "memory" | "disk")}><option value="memory">Memory · pending samples lost on restart</option><option value="disk">Disk · experimental restart recovery</option></select></label>
        {bufferMode === "disk" && <><p className="measurement-copy">Qualify Telegraf 1.40.3 with reserved disk space, storage alarms and a crash/restart exercise. Disk buffering has no built-in size limit. Drain the backlog before changing the approved configuration or credentials; samples older than 24 hours require repair.</p><label>Storage and restart qualification evidence<textarea required maxLength={4000} value={bufferEvidence} onChange={(event) => setBufferEvidence(event.target.value)} /></label></>}
        <label>Enrollment / change reason<textarea required maxLength={4000} value={reason} onChange={(event) => setReason(event.target.value)} /></label>
        <p className="measurement-copy">A different lead or administrator approves the target, template and monitoring policy. Supply upstream passwords on the collector through protected environment variables.</p>
        <button className="button primary" disabled={busy || !available.length}>Submit for approval</button>
      </form>
    </details>}
    {active && canEngineer && <details><summary>Approved Telegraf configuration</summary><button className="button" onClick={async () => {
      const ticket = gate.begin("configuration"); setError(null); setConfig(null); setCopiedConfig(false);
      try { const result = await request<{ config: string; definition_hash: string; revision: number }>(`${endpoint}/collector-config`);
        if (!gate.current(ticket)) return;
        if (result.definition_hash !== active.definition_hash || result.revision !== active.revision || typeof result.config !== "string") throw new Error("Configuration response could not be verified. Refresh the current collector.");
        setConfig({ ticket, value: result.config });
      } catch (cause) { if (gate.current(ticket)) setError({ ticket, value: (cause as Error).message }); }
    }}>Generate configuration</button>{config && <><pre className="evidence-block" dir="ltr">{config}</pre><div className="log-actions"><button type="button" className="button" onClick={() => { void copyText(config).then((ok) => { if (!ok) return; setCopiedConfig(true); window.setTimeout(() => setCopiedConfig(false), 1800); }); }}><Icon name={copiedConfig ? "check" : "copy"} width="13" height="13" />{copiedConfig ? "Copied telegraf.conf" : "Copy telegraf.conf"}</button><button type="button" className="button" onClick={() => { const url = URL.createObjectURL(new Blob([config], { type: "application/toml" })); const link = document.createElement("a"); link.href = url; link.download = "telegraf.conf"; link.click(); URL.revokeObjectURL(url); }}>Download telegraf.conf</button></div></>}</details>}
    {active && canEngineer && <AdmissionCapacityPanel connector={connector} base={base} context={contextKey} wholeWorkspace={wholeWorkspace} />}
    {active && canEngineer && <CollectorReplayPanel base={base} workspace={base.split("/").at(-1) || ""} connector={connector.id} definition={active} csrf={csrf} context={contextKey} />}
    {active && <MetricConditions key={connector.id} connector={connector} base={base} actorId={actorId} authorityKey={authorityKey} csrf={csrf} canEngineer={canEngineer} canApprove={canApprove} busy={busy} onAction={onAction} onOpen={onOpen} />}
    {active?.template === "flow_ipfix" && <FlowInvestigation connector={connector} base={base} authorityKey={authorityKey} onAsset={(id) => onOpen("assets", id)} />}
    {active?.template === "probe_service" && <ServiceDiagnosticsPanel connector={connector} base={base} authorityKey={authorityKey} />}
    {active && <details><summary>Inspect metric readings</summary><CollectorMetricExplorer key={contextKey} connector={connector} base={base} live={connector.state !== "disabled"} /></details>}
  </section>;
}
