import { useEffect, useId, useState } from "react";
import { dateLabel, request, type Entity } from "./api";
import { BaselineEvidence, baselineWellFormed, FlowEvidenceView, flowSnapshotWellFormed, type FlowSnapshot } from "./FlowInvestigation";
import { utcDateTimeLocalToIso } from "./operationalFormatting";

export type NetworkProfile = { sampling_status?: string; sensor_id: string; run_id: string; engine_version: string; policy_sha256: string; mode: string; observed_asset_ids: string[]; declared_paths: string[]; capture_from: string; capture_to: string; freshness_seconds: number };
type Metadata = { native_sha256: string; schema_version: number; profile_hash: string; kind: string; observed_at: string; uid?: string; src?: string; dst?: string; src_port?: string; dst_port?: string; protocol?: string; fields: Record<string, string> };
type Finding = { id: string; version: number; name: string; state: string; owner_id: string; disposition: string; receipt_id: string; network_sha256: string; incident_links: { incident_id: string; audience: string }[]; timeline: { at: string; action: string; reason: string; actor_id: string }[] };
export type SensorSnapshot = { baseline?: NonNullable<FlowSnapshot["baseline"]>; source_id: string; name: string; site: string; engine: string; profile: NetworkProfile; profile_hash: string; from: string; to: string; coverage: { state: string; mode: string; declared_paths: string[]; loss_state: string; reported_capture_drops: string; latest_record_at: string; health_record_at: string; measurement_note: string }; items: { receipt_id: string; network_sha256: string; record: Metadata }[]; joins: { connection_receipt: string; metadata_receipt: string; uid: string; kind: string }[]; findings: Finding[]; total: number; retained_records: number; record_limit: number; more_available: boolean; measurement_note: string };
export type NetworkSnapshot = { workspace_id: string; record_id: string; record_version: number; kind: string; as_of: string; from: string; to: string; assets: { id: string; name: string; site: string }[]; flows: FlowSnapshot[]; sensors: SensorSnapshot[]; service_history: { asset_id: string; items: { receipt_id: string; sampled_at: string; diagnostic: { stage: string; fields: Record<string, number> } }[]; more_history_available: boolean }[]; more_available: boolean; measurement_note: string };
const clock = (v: unknown) => typeof v === "string" && Number.isFinite(Date.parse(v));
const digest = (v: unknown) => typeof v === "string" && /^[a-f0-9]{64}$/.test(v);
const strings = (v: unknown, limit: number): v is string[] => Array.isArray(v) && v.length <= limit && v.every((s) => typeof s === "string");
export function sensorSnapshotWellFormed(v: unknown): v is SensorSnapshot {
  if (!v || typeof v !== "object") return false;
  const s = v as SensorSnapshot;
  return [s.source_id, s.name, s.site, s.measurement_note].every((v) => typeof v === "string") && [s.from, s.to].every(clock) && digest(s.profile_hash) && ["zeek", "suricata"].includes(s.engine) &&
    !!s.profile && [s.profile.sensor_id, s.profile.run_id, s.profile.engine_version].every((v) => typeof v === "string") && digest(s.profile.policy_sha256) && ["offline", "passive"].includes(s.profile.mode) && strings(s.profile.observed_asset_ids, 16) && strings(s.profile.declared_paths, 16) &&
    !!s.coverage && [s.coverage.state, s.coverage.loss_state, s.coverage.reported_capture_drops, s.coverage.measurement_note].every((v) => typeof v === "string") && strings(s.coverage.declared_paths, 16) &&
    [s.total, s.retained_records].every((v) => Number.isInteger(v) && v >= 0 && v <= 5000) && s.record_limit === 5000 && (s.baseline === undefined || baselineWellFormed(s.baseline)) && typeof s.more_available === "boolean" &&
    Array.isArray(s.items) && s.items.length <= 50 && s.items.every((e) => !!e && typeof e.receipt_id === "string" && digest(e.network_sha256) && !!e.record && digest(e.record.native_sha256) && e.record.schema_version === 1 && e.record.profile_hash === s.profile_hash && clock(e.record.observed_at) && ["conn", "dns", "tls", "alert", "stats"].includes(e.record.kind) && !!e.record.fields && Object.entries(e.record.fields).every(([k, v]) => typeof k === "string" && typeof v === "string")) &&
    Array.isArray(s.joins) && s.joins.length <= 50 && s.joins.every((j) => !!j && [j.uid, j.kind, j.connection_receipt, j.metadata_receipt].every((v) => typeof v === "string") && s.items.some((e) => e.receipt_id === j.connection_receipt) && s.items.some((e) => e.receipt_id === j.metadata_receipt)) &&
    Array.isArray(s.findings) && s.findings.length <= 50 && s.findings.every((f) => !!f && [f.id, f.name, f.state, f.owner_id, f.disposition, f.receipt_id].every((v) => typeof v === "string") && Number.isInteger(f.version) && f.version > 0 && Array.isArray(f.incident_links) && f.incident_links.length <= 20 && Array.isArray(f.timeline) && f.timeline.length <= 100);
}
export function networkSnapshotCurrent(v: unknown, ws: string, id: string, version: number, kind: string): v is NetworkSnapshot {
  if (!v || typeof v !== "object") return false;
  const s = v as NetworkSnapshot;
  return s.workspace_id === ws && s.record_id === id && s.record_version === version && s.kind === kind && [s.as_of, s.from, s.to].every(clock) && typeof s.measurement_note === "string" && typeof s.more_available === "boolean" &&
    Array.isArray(s.assets) && s.assets.length <= 5 && s.assets.every((a) => !!a && [a.id, a.name, a.site].every((v) => typeof v === "string")) &&
    Array.isArray(s.flows) && s.flows.length <= 20 && s.flows.every((f) => flowSnapshotWellFormed(f) && f.workspace_id === ws && f.from === s.from && f.to === s.to) &&
    Array.isArray(s.sensors) && s.sensors.length <= 20 && s.sensors.every((x) => sensorSnapshotWellFormed(x) && x.from === s.from && x.to === s.to && x.profile.observed_asset_ids.some((id) => s.assets.some((a) => a.id === id))) &&
    Array.isArray(s.service_history) && s.service_history.length <= 5 && s.service_history.every((h) => !!h && s.assets.some((a) => a.id === h.asset_id) && Array.isArray(h.items) && h.items.length <= 100 && h.items.every((i) => !!i && typeof i.receipt_id === "string" && clock(i.sampled_at) && !!i.diagnostic && typeof i.diagnostic.stage === "string" && !!i.diagnostic.fields));
}
const words = (v: string) => v.replaceAll("_", " ");
export function SensorEvidenceView({ snapshot, children }: { snapshot: SensorSnapshot; children?: React.ReactNode }) {
  if (!sensorSnapshotWellFormed(snapshot)) return <p role="alert">Sensor evidence is malformed. Refresh its source.</p>;
  const s = snapshot;
  return <article className="network-sensor"><header><div><span className="eyebrow">{s.engine.toUpperCase()} METADATA</span><h4>{s.name}</h4></div><span className="network-uncertain">{words(s.coverage.state)}</span></header>
    <dl className="network-facts"><div><dt>Sensor / analysis run</dt><dd>{s.profile.sensor_id} / {s.profile.run_id}</dd></div><div><dt>Engine version</dt><dd>{s.profile.engine_version}</dd></div><div><dt>Reported capture drops</dt><dd>{s.coverage.loss_state === "reported_counter" ? s.coverage.reported_capture_drops : "Unknown · counter absent"}</dd></div><div><dt>Records in this window</dt><dd>{s.total} · {s.retained_records} / {s.record_limit} retained</dd></div></dl>
    <p className="measurement-copy">Declared paths: {s.coverage.declared_paths.join(" · ")}. {s.coverage.measurement_note}</p>
    {!s.items.length && <p>No admitted records in this interval. Observation coverage is unknown.</p>}
    <ul className="network-records">{s.items.map((e) => <li key={e.receipt_id}><span className="network-kind">{e.record.kind.toUpperCase()}</span><div><p><bdi className="technical-value" dir="ltr">{e.record.src ? `${e.record.src}:${e.record.src_port} → ${e.record.dst}:${e.record.dst_port} / ${e.record.protocol}` : "Sensor counters"}</bdi></p><small><bdi className="technical-value" dir="ltr">{dateLabel(e.record.observed_at, true)}</bdi>{e.record.uid && ` · UID ${e.record.uid}`}</small><dl>{Object.entries(e.record.fields).map(([k, v]) => <div key={k}><dt>{words(k)}</dt><dd><bdi className="technical-value" dir="ltr">{v}</bdi></dd></div>)}</dl><details><summary>Receipt and fingerprint</summary><p><code>{e.receipt_id}</code></p><p><code>{e.network_sha256}</code></p><p>Native record SHA-256 <code>{e.record.native_sha256}</code></p></details></div></li>)}</ul>
    {!!s.joins.length && <details><summary>{s.joins.length} connection metadata associations</summary><ul>{s.joins.map((j) => <li key={`${j.connection_receipt}:${j.metadata_receipt}`}>{j.uid} · {j.kind} · {j.connection_receipt} → {j.metadata_receipt}</li>)}</ul><p className="measurement-copy">Same source, sensor, analysis run, tuple and bounded connection clock. This does not establish causality.</p></details>}
    {s.baseline && <BaselineEvidence baseline={s.baseline} />}{children}{s.more_available && <p>Showing 50 recent records. Narrow or move the interval to inspect other records.</p>}
    <details><summary>Reviewed profile and policy fingerprint</summary><p>{s.profile_hash}</p><p>Policy {s.profile.policy_sha256}</p><p>Capture interval <bdi className="technical-value" dir="ltr">{dateLabel(s.profile.capture_from, true)}</bdi> → <bdi className="technical-value" dir="ltr">{dateLabel(s.profile.capture_to, true)}</bdi></p></details>
  </article>;
}
function FindingControl({ finding: f, base, editable, actorId, csrf, incidents = [], onRefresh }: { finding: Finding; base: string; editable: boolean; actorId: string; csrf?: string; incidents?: Entity[]; onRefresh: () => void }) {
  const listId = useId();
  const [action, setAction] = useState(f.state === "new" ? "acknowledge" : f.state === "acknowledged" ? "investigate" : f.state === "investigating" ? "disposition" : "close"), [reason, setReason] = useState(""), [owner, setOwner] = useState(actorId), [incident, setIncident] = useState(""), [disposition, setDisposition] = useState("inconclusive"), [error, setError] = useState(""), [busy, setBusy] = useState(false);
  return <article className="network-finding"><header><h4>{f.name}</h4><strong>{words(f.state)}</strong></header><p>Owner: {f.owner_id || "Unassigned"} · Disposition: {words(f.disposition) || "Pending investigation"}</p><p className="measurement-copy">Retained point finding. Operator actions record assessments; source silence cannot clear it.</p>
    {f.incident_links.map((link) => <p key={link.incident_id}>Linked incident <code>{link.incident_id}</code> · {link.audience}</p>)}
    {editable && f.state !== "closed" && <form onSubmit={async (event) => { event.preventDefault(); if (busy || !reason.trim()) return; setBusy(true); setError(""); try { await request(`${base}/network/findings/${f.id}/${action}`, { method: "POST", version: f.version, csrf, body: { reason, ...(action === "assign" ? { owner_id: owner } : {}), ...(action === "disposition" ? { disposition } : {}), ...(action === "link-incident" ? { incident_id: incident } : {}) } }); setReason(""); onRefresh(); } catch (cause) { setError((cause as Error).message); } finally { setBusy(false); } }}>
      <label>Finding action<select value={action} onChange={(e) => setAction(e.target.value)} disabled={busy}>{[...(f.state === "new" ? ["acknowledge"] : []), ...(f.state === "acknowledged" ? ["investigate"] : []), ...(f.state === "investigating" ? ["disposition"] : []), ...(f.state === "disposed" ? ["close"] : []), "assign", "link-incident"].map((a) => <option key={a} value={a}>{words(a.replaceAll("-", " "))}</option>)}</select></label>
      {action === "assign" && <label>Eligible responder<input required data-technical dir="ltr" list={`${listId}-responders`} value={owner} onChange={(e) => setOwner(e.target.value)} maxLength={36} disabled={busy} placeholder="Responder ID (defaults to you)" /><datalist id={`${listId}-responders`}><option value={actorId}>Current operator (you)</option>{f.owner_id && f.owner_id !== actorId && <option value={f.owner_id}>Current owner</option>}</datalist></label>}
      {action === "link-incident" && <label>Incident<input required data-technical dir="ltr" list={incidents.length ? `${listId}-incidents` : undefined} value={incident} onChange={(e) => setIncident(e.target.value)} maxLength={36} disabled={busy} placeholder={incidents.length ? "Choose incident or enter UUID" : "Existing incident UUID"} />{incidents.length > 0 && <datalist id={`${listId}-incidents`}>{incidents.map((item) => <option key={item.id} value={item.id}>{String(item.summary || item.title || item.number || item.id)}</option>)}</datalist>}</label>}
      {action === "disposition" && <label>Assessment<select value={disposition} onChange={(e) => setDisposition(e.target.value)} disabled={busy}>{["inconclusive", "benign", "false_positive", "confirmed"].map((d) => <option key={d} value={d}>{words(d)}</option>)}</select></label>}
      <label>Review reason<textarea required value={reason} onChange={(e) => setReason(e.target.value)} maxLength={1024} rows={2} disabled={busy} /></label><button className="button" disabled={busy || !reason.trim()}>Record action</button>{error && <p role="alert">{error} Refresh evidence before retrying.</p>}
    </form>}
    <details><summary>Operator history · {f.timeline.length} actions</summary><ol>{f.timeline.map((e, i) => <li key={i}><bdi className="technical-value" dir="ltr">{dateLabel(e.at, true)}</bdi> · {e.action} · {e.actor_id}<p>{e.reason}</p></li>)}</ol><p>Original receipt <code>{f.receipt_id}</code></p></details>
  </article>;
}
export function NetworkInvestigation({ base, authorityKey, id, version, kind, editable, actorId, csrf, incidents = [], refreshKey = "" }: { base: string; authorityKey: string; id: string; version: number; kind: "alerts" | "incidents" | "source"; editable: boolean; actorId: string; csrf?: string; incidents?: Entity[]; refreshKey?: string }) {
  const [window, setWindow] = useState("1h"), [to, setTo] = useState(""), [endDraft, setEndDraft] = useState(""), [cycle, setCycle] = useState(0), [loaded, setLoaded] = useState<{ key: string; value: NetworkSnapshot | SensorSnapshot } | null>(null), [error, setError] = useState<{ key: string; message: string } | null>(null);
  const key = JSON.stringify([base, authorityKey, id, version, kind, window, to, cycle, refreshKey]);
  const query = new URLSearchParams({ window, ...(to ? { to } : {}) }).toString();
  useEffect(() => { const abort = new AbortController(); setLoaded(null); setError(null); const path = kind === "source" ? `/network/sources/${id}` : `/${kind}/${id}/network`; request<NetworkSnapshot | SensorSnapshot>(`${base}${path}?${query}`, { signal: abort.signal }).then((v) => { if (abort.signal.aborted) return; if (kind === "source" ? !sensorSnapshotWellFormed(v) || v.source_id !== id : !networkSnapshotCurrent(v, base.split("/").at(-1) || "", id, version, kind)) throw new Error("Network evidence no longer matches the current record and scope."); setLoaded({ key, value: v }); }).catch((cause: Error) => { if (!abort.signal.aborted) setError({ key, message: cause.message }); }); return () => abort.abort(); }, [key]);
  const snapshot = loaded?.key === key ? loaded.value : null;
  function sensor(s: SensorSnapshot) { return <SensorEvidenceView key={s.source_id} snapshot={s}>{s.findings.map((f) => <FindingControl key={`${key}:${f.id}:${f.version}`} finding={f} base={base} editable={editable} actorId={actorId} csrf={csrf} incidents={incidents} onRefresh={() => setCycle((v) => v + 1)} />)}</SensorEvidenceView>; }
  return <section className="network-investigation" aria-label="Network evidence in a shared time window"><header><div><span className="eyebrow">Network investigation</span><h3>Traffic, protocols and point findings</h3></div><button type="button" className="button" onClick={() => setCycle((v) => v + 1)}>Refresh network evidence</button></header>
    <form className="network-window" onSubmit={(e) => { e.preventDefault(); if (!endDraft.trim()) { setTo(""); return; } const iso = utcDateTimeLocalToIso(endDraft); if (!iso) { setError({ key, message: "Use a valid UTC end timestamp." }); return; } setTo(iso); }}><label>Shared interval<select value={window} onChange={(e) => setWindow(e.target.value)}>{["15m", "1h", "6h", "24h"].map((v) => <option key={v}>{v}</option>)}</select></label><label>End timestamp (UTC · blank uses now)<input type="datetime-local" value={endDraft} onChange={(e) => setEndDraft(e.target.value)} /></label>{endDraft && <button type="button" className="button subtle" onClick={() => { setEndDraft(""); setTo(""); }}>Use now</button>}<button className="button" type="submit">Apply interval</button></form>
    {error?.key === key ? <p role="alert">Network evidence unavailable: {error.message}</p> : !snapshot ? <p role="status">Reading currently permitted network evidence…</p> : kind === "source" ? sensor(snapshot as SensorSnapshot) : (() => { const s = snapshot as NetworkSnapshot; return <><p className="measurement-copy"><bdi className="technical-value" dir="ltr">{dateLabel(s.from, true)}</bdi> → <bdi className="technical-value" dir="ltr">{dateLabel(s.to, true)}</bdi> · {s.assets.map((a) => a.name).join(" · ") || "No related assets in scope"}</p>{!s.flows.length && !s.sensors.length && !s.service_history.length && <p>No reviewed network observation sources are mapped to these assets. Register a metadata source or independently approve a flow observation mapping.</p>}{s.flows.map((f) => <FlowEvidenceView key={f.connector_id} snapshot={f} />)}{s.sensors.map(sensor)}{s.service_history.map((h) => <article className="network-sensor" key={h.asset_id}><h4>Retained service stages</h4>{!h.items.length && <p>No trusted stage receipts in this interval.</p>}{h.items.map((i) => <details key={i.receipt_id}><summary>{i.diagnostic.stage.toUpperCase()} · <bdi className="technical-value" dir="ltr">{dateLabel(i.sampled_at, true)}</bdi></summary><p>{Object.entries(i.diagnostic.fields).map(([k, v]) => `${words(k)}: ${v}`).join(" · ")}</p><p>Receipt {i.receipt_id}</p></details>)}{h.more_history_available && <p>History was bounded at 100 receipts. Earlier stage coverage is unknown here.</p>}</article>)}{s.more_available && <p>Additional related assets or sources require a narrower investigation.</p>}<p className="measurement-copy">{s.measurement_note}</p></>; })()}
  </section>;
}

export function NetworkWorkspace({
  base,
  authorityKey,
  editable,
  actorId,
  csrf,
  incidents = [],
  onOpenLogSources,
}: {
  base: string;
  authorityKey: string;
  editable: boolean;
  actorId: string;
  csrf?: string;
  incidents?: Entity[];
  onOpenLogSources: () => void;
}) {
  type SourceRow = { id: string; version: number; name?: string; site?: string; state?: string; source_type?: string };
  const [sources, setSources] = useState<SourceRow[] | null>(null);
  const [loadError, setLoadError] = useState("");
  const [selectedId, setSelectedId] = useState("");

  useEffect(() => {
    const abort = new AbortController();
    setSources(null);
    setLoadError("");
    request<{ items?: SourceRow[] }>(`${base}/logs/sources`, { signal: abort.signal })
      .then((res) => {
        if (abort.signal.aborted) return;
        const rows = (res.items || []).filter(
          (r) => (r.source_type === "zeek" || r.source_type === "suricata") && r.state === "enabled",
        );
        setSources(rows);
        setSelectedId((prev) => (rows.some((r) => r.id === prev) ? prev : rows[0]?.id || ""));
      })
      .catch((cause: Error) => {
        if (!abort.signal.aborted) setLoadError(cause.message);
      });
    return () => abort.abort();
  }, [base, authorityKey]);

  if (loadError) {
    return (
      <section className="operational-panel" aria-label="Network security workspace">
        <p className="error-banner" role="alert">Network sources unavailable: {loadError}</p>
      </section>
    );
  }
  if (!sources) {
    return (
      <section className="operational-panel" aria-label="Network security workspace">
        <p role="status">Reading enabled Zeek and Suricata network sensors…</p>
      </section>
    );
  }
  const active = sources.find((s) => s.id === selectedId) || sources[0] || null;
  if (!active) {
    return (
      <section className="operational-panel" aria-label="Network security workspace">
        <h2>No enabled Zeek or Suricata sensors</h2>
        <p className="measurement-copy">
          Register and independently enable a Zeek or Suricata metadata source to inspect connection logs, DNS/TLS associations, capture drop counters, and point security findings.
        </p>
        <div className="log-actions">
          <button type="button" className="button primary" onClick={onOpenLogSources}>
            Open log sources
          </button>
        </div>
      </section>
    );
  }
  return (
    <section className="metrics-page" aria-label="Network security workspace">
      <div className="metric-collector-picker">
        <label>
          Network metadata sensor
          <select value={active.id} onChange={(e) => setSelectedId(e.target.value)}>
            {sources.map((s) => (
              <option key={s.id} value={s.id}>
                {s.name || s.id} · {(s.source_type || "sensor").toUpperCase()} · {s.site || "Workspace"}
              </option>
            ))}
          </select>
        </label>
        <div className="log-actions">
          <button type="button" className="button secondary" onClick={onOpenLogSources}>
            Manage sensor sources ({sources.length})
          </button>
        </div>
      </div>
      <NetworkInvestigation
        key={`${active.id}:${active.version}`}
        base={base}
        authorityKey={authorityKey}
        id={active.id}
        version={active.version}
        kind="source"
        editable={editable}
        actorId={actorId}
        csrf={csrf}
        incidents={incidents}
      />
    </section>
  );
}
