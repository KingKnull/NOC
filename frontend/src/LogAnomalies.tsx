import { useEffect, useRef, useState } from "react";
import { dateLabel, request } from "./api";
import { Icon } from "./icons";

// Statistically derived anomalies (deterministic detectors; ADR-011 forbids
// ML). Every value rendered here comes from the API — no derived placeholders.

export type LogAnomaly = {
  id: string; version: number; state: string; severity: string; type: string;
  description: string; hostname?: string; asset_id?: string; source_id?: string;
  group_key: string; group_values: Record<string, string>;
  window_start: string; window_end: string; detected_at: string;
  expected_baseline?: number; observed_value?: number; deviation_score?: number;
  anomaly_score?: number; confidence?: number; score_breakdown?: Record<string, number>;
  explanation: string; detection_method: string; model_version: string;
  baseline_state: string; event_ids?: string[]; template?: string; template_id?: string;
  alert_id?: string; alert_routing?: string; feedback?: string; feedback_note?: string;
  investigation_id?: string; cooldown_until?: string; cooldown_alert_id?: string;
};
export type AnomalyOverview = {
  total_anomalies: number; open_anomalies: number; critical_anomalies: number; warning_anomalies: number;
  info_anomalies: number; templates_tracked: number; baselines_total: number;
  baselines_by_state: Record<string, number>; detectors_total: number; detectors_enabled: number;
  engine_state: string; model_version: string; detection_method: string;
  storage: { available: boolean; backend: string; detail?: string };
  evidence_store: string; attack_chain_claimed: boolean;
  counts_complete?: boolean;
};
export type LogBaseline = {
  id: string; version: number; state: string; key: string; sample_count: number;
  trained_at: string; expires_at?: string; bucket_seconds?: number; retrained_at?: string; retrained_by?: string;
  definition?: { samples?: number; median?: number; mad?: number; mean?: number; ewma?: number; stddev?: number };
};
export type LogDetector = {
  id: string; version: number; state: string;
  definition: { type: string; name?: string; group_by?: string[]; window_seconds: number; threshold: number; min_samples: number; learning_seconds?: number; cooldown_seconds?: number; severity?: string; enabled?: boolean; novelty_min_count?: number; rare_share?: number; min_repetitions?: number; baseline_update?: string; exclude_templates?: string[]; sequences?: Record<string, unknown>[] };
};
export type LogTemplate = { id: string; version: number; count: number; first_seen?: string; last_seen?: string; definition?: { template?: string; application?: string; source_type?: string; namespace?: string } };
type Investigation = { id: string; anomaly_id: string; state: string; owner_id: string; rationale?: string; note?: string; event_ids?: string[]; explanation?: string; created_at: string; window_start?: string; window_end?: string; assets?: string[]; users?: string[] };

const text = (value: unknown) => value === null || value === undefined ? "" : String(value);

// Persisted definitions contain server-owned identity fields. Only authored
// configuration belongs in the version-fenced update request.
export function detectorUpdateBody(detector: LogDetector, patch: Record<string, unknown>): Record<string, unknown> {
  const allowed = new Set(["type", "name", "group_by", "window_seconds", "threshold", "min_samples", "learning_seconds", "cooldown_seconds", "severity", "enabled", "exclude_templates", "sequences", "novelty_min_count", "rare_share", "min_repetitions", "baseline_update"]);
  return { ...Object.fromEntries(Object.entries(detector.definition).filter(([key]) => allowed.has(key))), ...patch };
}
const num = (value: unknown, digits = 2) => typeof value === "number" && Number.isFinite(value) ? value.toLocaleString(undefined, { maximumFractionDigits: digits }) : "Unavailable";

// Query strings are part of the request path handed to this validator, so
// matching on the raw path would let "/logs/anomalies?limit=200" skip every
// shape check and be accepted unchecked. Compare route segments only.
const anomalyRoute = (path: string) => path.split("?")[0].replace(/\/+$/, "");

const anomalyItems = (value: unknown, check: (item: Record<string, unknown>) => boolean): boolean =>
  Array.isArray(value) && value.every(item => !!item && typeof item === "object" && !Array.isArray(item) && check(item as Record<string, unknown>));

export const anomalyResponseValid = (path: string, data: unknown): boolean => {
  if (!data || typeof data !== "object" || Array.isArray(data)) return false;
  const row = data as Record<string, unknown>;
  const route = anomalyRoute(path);
  // The single-anomaly route shares its prefix with the queue, so it is matched
  // first; the trailing segment of a list route is a fixed name, an id is not.
  // /logs/anomaly-overview and /logs/anomaly-investigations are distinct exact
  // routes and do not match either pattern.
  if (/\/logs\/anomalies\/[^/]+$/.test(route)) return typeof row.id === "string" && typeof row.explanation === "string";
  if (route.endsWith("/logs/anomalies")) return anomalyItems(row.items, item => typeof item.id === "string") && typeof row.count === "number";
  if (route.endsWith("/logs/anomaly-overview")) return typeof row.total_anomalies === "number" && typeof row.engine_state === "string" && !!row.storage;
  if (route.endsWith("/logs/baselines")) return anomalyItems(row.items, item => typeof item.key === "string") && typeof row.count === "number";
  if (route.endsWith("/logs/detectors")) return anomalyItems(row.items, item => !!item.definition && typeof item.definition === "object") && typeof row.count === "number";
  if (route.endsWith("/logs/templates")) return anomalyItems(row.items, () => true) && typeof row.count === "number";
  if (route.endsWith("/logs/anomaly-investigations")) return anomalyItems(row.items, item => typeof item.id === "string") && typeof row.count === "number";
  // An unrecognized anomaly-shaped path is not evidence of a valid shape.
  return false;
};

const severityClass = (severity: string) => severity === "critical" ? "log-critical" : severity === "warning" ? "log-warning" : "";
const engineCopy: Record<string, string> = {
  disabled: "No detector is enabled. Defaults exist as disabled drafts that need review.",
  learning: "Detectors are enabled but baselines have not accumulated enough complete windows yet.",
  insufficient_data: "Enabled detectors have no retained evidence in the window; nothing is inferred.",
  detecting: "Ready baselines exist. New detections require a successful evaluation of retained events.",
  unavailable: "Log storage is unavailable. Detection cannot be confirmed until storage access recovers.",
};

export function AnomalyOverviewPanel({ overview, onEvaluate, canConfigure, busy }: { overview: AnomalyOverview; onEvaluate: () => void; canConfigure: boolean; busy: boolean }) {
  const baselines = overview.baselines_by_state || {};
  return <>
    {overview.counts_complete === false && <p className="log-notice" role="status">Counts cover a bounded sample of retained records. Workspace totals may be higher.</p>}
    <dl className="log-metrics">
      {([["Detected anomalies", num(overview.total_anomalies, 0)], ["Open", num(overview.open_anomalies, 0)], ["Critical", num(overview.critical_anomalies, 0)], ["Warning", num(overview.warning_anomalies, 0)], ["Templates tracked", num(overview.templates_tracked, 0)], ["Baselines", num(overview.baselines_total, 0)], ["Detectors enabled", `${num(overview.detectors_enabled, 0)} / ${num(overview.detectors_total, 0)}`]] as [string, string][]).map(([label, value]) => <div key={label}><dt>{label}</dt><dd>{value}</dd></div>)}
    </dl>
    <section className="log-card">
      <header><h3>Detection engine</h3><span className={`log-status ${overview.engine_state === "detecting" ? "" : "log-warning"}`}>{overview.engine_state.replaceAll("_", " ")}</span></header>
      <p>{engineCopy[overview.engine_state] || "Engine state reported by the backend."}</p>
      <dl className="log-inline-facts">
        <div><dt>Method</dt><dd>{overview.detection_method}</dd></div>
        <div><dt>Model version</dt><dd><bdi className="technical-value" dir="ltr">{overview.model_version}</bdi></dd></div>
        <div><dt>Baseline states</dt><dd>{Object.keys(baselines).length ? Object.entries(baselines).map(([state, count]) => `${state}: ${count}`).join(" · ") : "No baselines persisted yet"}</dd></div>
        <div><dt>Evidence store</dt><dd>{overview.evidence_store}</dd></div>
        <div><dt>Search storage</dt><dd>{overview.storage.backend} · {overview.storage.available ? "available" : "unavailable"}{overview.storage.detail ? ` · ${overview.storage.detail}` : ""}</dd></div>
      </dl>
      <p className="measurement-copy">Anomaly score ranks deviation for triage. It is not a probability of compromise and AETHER does not claim an attack chain from statistical deviation alone.</p>
      {canConfigure && <button className="button secondary" disabled={busy} onClick={onEvaluate}><Icon name="refresh" />Evaluate detectors now</button>}
    </section>
  </>;
}

export function AnomalyQueue({ anomalies, count, canWrite, canConfigure, busy, onFeedback, onInvestigate, onEvaluate }: {
  anomalies: LogAnomaly[]; count: number; canWrite: boolean; canConfigure: boolean; busy: boolean;
  onFeedback: (id: string, feedback: string) => Promise<void>; onInvestigate: (id: string, note: string) => Promise<void>; onEvaluate: () => void;
}) {
  const [severity, setSeverity] = useState("");
  const [type, setType] = useState("");
  const [state, setState] = useState("");
  const [open, setOpen] = useState<string>("");
  const [note, setNote] = useState("");
  const types = [...new Set(anomalies.map(item => item.type))].sort();
  const filtered = anomalies.filter(item => (!severity || item.severity === severity) && (!type || item.type === type) && (!state || item.state === state));
  return <>
    <div className="log-section-heading"><div><h2>Anomaly queue</h2><p>{count} detection records in this workspace scope, newest first. Filters apply to the loaded page.</p></div><div className="log-actions">{canConfigure && <button className="button secondary" disabled={busy} onClick={onEvaluate}><Icon name="refresh" />Evaluate now</button>}</div></div>
    <div className="log-field-grid">
      <label>Severity<select value={severity} onChange={event => setSeverity(event.target.value)}><option value="">All severities</option>{["critical", "warning", "info"].map(value => <option key={value} value={value}>{value}</option>)}</select></label>
      <label>Detector type<select value={type} onChange={event => setType(event.target.value)}><option value="">All detectors</option>{types.map(value => <option key={value} value={value}>{value}</option>)}</select></label>
      <label>Status<select value={state} onChange={event => setState(event.target.value)}><option value="">All statuses</option>{["open", "investigating", "closed"].map(value => <option key={value} value={value}>{value}</option>)}</select></label>
    </div>
    {!anomalies.length ? <p className="log-empty">No anomalies persisted yet. Anomalies appear only after enabled detectors have learned a baseline from retained events and observe a deviation.</p> : !filtered.length ? <p className="log-empty">No anomaly on this page matches the selected filters.</p> : <div className="log-record-list">{filtered.map(item => <article className="log-record" key={item.id}>
      <header><h3>{item.description}</h3><span className={`log-status ${severityClass(item.severity)}`}>{item.severity} · {item.type}</span></header>
      <dl className="log-inline-facts">
        <div><dt>Affected host / asset</dt><dd>{item.hostname || item.group_values?.hostname || item.asset_id || "Workspace"}</dd></div>
        <div><dt>Observed</dt><dd className="numeric-value">{num(item.observed_value)}</dd></div>
        <div><dt>Expected baseline</dt><dd className="numeric-value">{num(item.expected_baseline)}</dd></div>
        <div><dt>Robust deviation</dt><dd className="numeric-value">{num(item.deviation_score)}</dd></div>
        <div><dt>Anomaly score</dt><dd className="numeric-value">{num(item.anomaly_score)}</dd></div>
        <div><dt>Confidence</dt><dd className="numeric-value">{num(item.confidence)}</dd></div>
        <div><dt>First seen</dt><dd>{dateLabel(item.window_start, true)}</dd></div>
        <div><dt>Last seen</dt><dd>{dateLabel(item.window_end, true)}</dd></div>
        <div><dt>Status</dt><dd>{item.state}{item.feedback ? ` · ${item.feedback.replaceAll("_", " ")}` : ""}</dd></div>
      </dl>
      <p className="measurement-copy">{item.explanation}</p>
      <details open={open === item.id} onToggle={event => setOpen((event.target as HTMLDetailsElement).open ? item.id : "")}>
        <summary>Score breakdown, evidence and lifecycle</summary>
        <dl className="log-inline-facts">
          <div><dt>Score components</dt><dd>{item.score_breakdown ? Object.entries(item.score_breakdown).map(([key, value]) => `${key}: ${num(value)}`).join(" · ") : "Not reported"}</dd></div>
          <div><dt>Detection method</dt><dd>{item.detection_method}</dd></div>
          <div><dt>Model version</dt><dd><bdi className="technical-value" dir="ltr">{item.model_version}</bdi></dd></div>
          <div><dt>Baseline state</dt><dd>{item.baseline_state}</dd></div>
          <div><dt>Group key</dt><dd><code>{item.group_key}</code></dd></div>
          <div><dt>Alert</dt><dd>{item.alert_routing === "cooldown_suppressed" ? `Paging cooldown until ${dateLabel(item.cooldown_until, true)} · prior alert ${item.cooldown_alert_id || "unavailable"}` : item.alert_id ? `${item.alert_id} · ${text(item.alert_routing)}` : "Not paged (info level or suppressed)"}</dd></div>
          {item.template && <div><dt>Template</dt><dd><code>{item.template}</code></dd></div>}
          {item.investigation_id && <div><dt>Investigation</dt><dd><code>{item.investigation_id}</code></dd></div>}
        </dl>
        {!!item.event_ids?.length && <p>Supporting event references: <code>{item.event_ids.join(", ")}</code></p>}
        {item.feedback_note && <p className="measurement-copy">Operator note: {item.feedback_note}</p>}
        <p className="measurement-copy">Supporting events are references into retained log storage. Open them in the Log explorer; original bytes remain under separate audit.</p>
      </details>
      <div className="log-actions">
        {canWrite && !item.feedback && ["true_positive", "false_positive", "expected_behavior", "benign_anomaly", "needs_investigation"].map(value => <button key={value} className="button secondary" disabled={busy} onClick={() => onFeedback(item.id, value)}>{value.replaceAll("_", " ")}</button>)}
        {canWrite && !item.investigation_id && <button className="button primary" disabled={busy} onClick={() => onInvestigate(item.id, note)}>Open investigation</button>}
      </div>
      {item.alert_id && <p className="measurement-copy">Acknowledge, assign and escalate through the existing Alerts workspace; log anomalies use the same alert lifecycle.</p>}
    </article>)}</div>}
    {canWrite && <label className="log-review-reason">Investigation note (optional)<input value={note} maxLength={2048} onChange={event => setNote(event.target.value)} placeholder="Why you are opening an investigation" /></label>}
  </>;
}

export function AnomalyEvidence({ root, anomaly, canWrite, busy, onInvestigate, onFeedback }: { root: string; anomaly: LogAnomaly; canWrite: boolean; busy: boolean; onInvestigate: (id: string, note: string) => Promise<void>; onFeedback: (id: string, feedback: string) => Promise<void> }) {
  const [events, setEvents] = useState<{ status: string; items: { event_id: string; timestamp: string; hostname: string; message: string; severity: string }[] }>({ status: "", items: [] });
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(false);
  const pending = useRef<AbortController | null>(null);
  useEffect(() => {
    setEvents({ status: "", items: [] }); setError(""); setLoading(false);
    return () => pending.current?.abort();
  }, [root, anomaly.id, anomaly.version]);
  async function load() {
    pending.current?.abort();
    const abort = new AbortController(); pending.current = abort;
    setEvents({ status: "", items: [] });
    setError("");
    const ids = (anomaly.event_ids || []).slice(0, 5);
    if (!ids.length) {
      setError("This anomaly has no retained event references.");
      return;
    }
    try {
      setLoading(true);
      const found = await Promise.all(ids.map(id => request<{ event_id: string; timestamp: string; hostname: string; message: string; severity: string }>(`${root}/events/${encodeURIComponent(id)}`, { signal: abort.signal })));
      if (abort.signal.aborted) return;
      setEvents({ status: "loaded", items: found });
    } catch (cause) {
      if (!abort.signal.aborted) setError((cause as Error).message);
    } finally {
      if (!abort.signal.aborted) setLoading(false);
    }
  }
  return <section className="log-card">
    <header><h3>Supporting events</h3><span>{anomaly.event_ids?.length || 0} references</span></header>
    <p className="measurement-copy">Reading event detail applies current authorization and scope. Message bodies are normalized; originals require audit permission in the Log explorer.</p>
    <button className="button secondary" disabled={busy || loading || !anomaly.event_ids?.length} onClick={load}>Read supporting events</button>
    {loading && <p role="status">Reading authorized supporting events…</p>}
    {error && <p className="error-banner" role="alert">{error}</p>}
    {events.items.map(item => <article className="log-record" key={item.event_id}><header><h3>{dateLabel(item.timestamp, true)}</h3><span className="log-status">{item.severity}</span></header><p>{dateLabel(item.timestamp, true)} · {item.hostname} · <code>{item.event_id}</code></p><pre className="log-event-message table-scroll" tabIndex={0} role="region" aria-label="Supporting event message">{item.message}</pre></article>)}
    {canWrite && <div className="log-actions">
      {!anomaly.investigation_id && <button className="button primary" disabled={busy} onClick={() => onInvestigate(anomaly.id, "")}>Open investigation</button>}
      {["true_positive", "false_positive", "expected_behavior"].map(value => <button key={value} className="button secondary" disabled={busy || value === anomaly.feedback} onClick={() => onFeedback(anomaly.id, value)}>{value.replaceAll("_", " ")}</button>)}
    </div>}
  </section>;
}

export function BaselineManager({ baselines, canConfigure, busy, onRetrain }: { baselines: LogBaseline[]; canConfigure: boolean; busy: boolean; onRetrain: (id: string) => Promise<void> }) {
  if (!baselines.length) return <p className="log-empty">No baselines persisted. Baselines appear after an enabled detector evaluates a retained window with enough complete samples.</p>;
  return <div className="log-record-list">{baselines.map(row => {
    const definition = row.definition || {};
    const expired = row.expires_at ? new Date(row.expires_at).getTime() < Date.now() : false;
    return <article className="log-record" key={row.id}>
      <header><h3><code>{row.key}</code></h3><span className={`log-status ${row.state === "ready" ? "" : "log-warning"}`}>{row.state}{expired ? " · expired" : ""}</span></header>
      <dl className="log-inline-facts">
        <div><dt>Sample count</dt><dd className="numeric-value">{num(row.sample_count, 0)}</dd></div>
        <div><dt>Median</dt><dd className="numeric-value">{num(definition.median)}</dd></div>
        <div><dt>MAD</dt><dd className="numeric-value">{num(definition.mad)}</dd></div>
        <div><dt>Mean / σ</dt><dd className="numeric-value">{num(definition.mean)} / {num(definition.stddev)}</dd></div>
        <div><dt>Bucket</dt><dd className="numeric-value">{row.bucket_seconds ? `${row.bucket_seconds}s` : "Not recorded"}</dd></div>
        <div><dt>Last trained</dt><dd>{row.trained_at ? dateLabel(row.trained_at, true) : "Never"}</dd></div>
        <div><dt>Expires</dt><dd>{row.expires_at ? dateLabel(row.expires_at, true) : "Not set"}</dd></div>
      </dl>
      {row.retrained_at && <p className="measurement-copy">Retraining requested {dateLabel(row.retrained_at, true)} by {row.retrained_by || "unknown operator"}; the baseline must re-learn from new complete windows before it can score again.</p>}
      {canConfigure && <div className="log-actions"><button className="button secondary" disabled={busy || row.state === "learning"} onClick={() => onRetrain(row.id)}>Reset and retrain</button></div>}
    </article>;
  })}</div>;
}

export function DetectorConfig({ detectors, canConfigure, busy, onSave }: { detectors: LogDetector[]; canConfigure: boolean; busy: boolean; onSave: (detector: LogDetector, patch: Record<string, unknown>) => Promise<void> }) {
  return <div className="log-record-list">{detectors.map(row => <DetectorRow key={row.id} detector={row} canConfigure={canConfigure} busy={busy} onSave={onSave} />)}</div>;
}

function DetectorRow({ detector, canConfigure, busy, onSave }: { detector: LogDetector; canConfigure: boolean; busy: boolean; onSave: (detector: LogDetector, patch: Record<string, unknown>) => Promise<void> }) {
  const definition = detector.definition;
  const [threshold, setThreshold] = useState(String(definition.threshold));
  const [window, setWindow] = useState(String(definition.window_seconds));
  const [minSamples, setMinSamples] = useState(String(definition.min_samples));
  const [learning, setLearning] = useState(String(definition.learning_seconds ?? 86400));
  const [cooldown, setCooldown] = useState(String(definition.cooldown_seconds ?? 0));
  const [minimum, setMinimum] = useState(String(definition.type === "novelty" ? definition.novelty_min_count || 1 : definition.min_repetitions || 2));
  const [rareShare, setRareShare] = useState(String(definition.rare_share || 0.02));
  const [update, setUpdate] = useState(definition.baseline_update || "rolling");
  const [excluded, setExcluded] = useState((definition.exclude_templates || []).join("\n"));
  const [sequences, setSequences] = useState(JSON.stringify(definition.sequences || [], null, 2));
  const [error, setError] = useState("");
  const enabled = detector.state === "enabled";
  const numeric = ["volume", "frequency", "statistical"].includes(definition.type);
  const baseline = definition.type !== "novelty" && definition.type !== "sequence";
  useEffect(() => {
    setThreshold(String(definition.threshold)); setWindow(String(definition.window_seconds)); setMinSamples(String(definition.min_samples));
    setLearning(String(definition.learning_seconds ?? 86400)); setCooldown(String(definition.cooldown_seconds ?? 0));
    setMinimum(String(definition.type === "novelty" ? definition.novelty_min_count || 1 : definition.min_repetitions || 2));
    setRareShare(String(definition.rare_share || 0.02)); setUpdate(definition.baseline_update || "rolling");
    setExcluded((definition.exclude_templates || []).join("\n")); setSequences(JSON.stringify(definition.sequences || [], null, 2)); setError("");
  }, [detector.id, detector.version]);
  async function save(state?: string) {
    setError("");
    try {
      const integer = (value: string, min: number, max: number, label: string) => {
        const parsed = Number(value);
        if (!value.trim() || !Number.isInteger(parsed) || parsed < min || parsed > max) throw new Error(`${label} must be a whole number between ${min} and ${max}.`);
        return parsed;
      };
      const patch: Record<string, unknown> = {
        window_seconds: integer(window, 10, 86400, "Observation window"), min_samples: integer(minSamples, 2, 720, "Minimum retained samples"),
        learning_seconds: integer(learning, 0, 2678400, "History validity"), cooldown_seconds: integer(cooldown, 0, 86400, "Paging cooldown"),
        ...(state ? { state } : {}),
      };
      if (numeric) {
        const value = Number(threshold);
        if (!threshold.trim() || !Number.isFinite(value) || value <= 0 || value > 100) throw new Error("Robust threshold must be greater than 0 and at most 100.");
        patch.threshold = value;
      }
      if (baseline) patch.baseline_update = update;
      if (definition.type === "frequency") patch.min_repetitions = integer(minimum, 2, 50000, "Minimum repeated events");
      if (definition.type === "novelty") {
        patch.novelty_min_count = integer(minimum, 1, 50000, "Minimum template events");
        const share = Number(rareShare);
        if (!rareShare.trim() || !Number.isFinite(share) || share <= 0 || share > 1) throw new Error("Rare template share must be greater than 0 and at most 1.");
        patch.rare_share = share;
        const templates = excluded.split("\n").map(value => value.trim()).filter(Boolean);
        if (templates.length > 128 || templates.some(value => value.length > 2048)) throw new Error("Supply at most 128 excluded templates, each at most 2048 characters.");
        patch.exclude_templates = templates;
      }
      if (definition.type === "sequence") {
        const value: unknown = JSON.parse(sequences);
        if (!Array.isArray(value) || value.length > 8 || value.some(item => !item || typeof item !== "object" || Array.isArray(item))) throw new Error("Supply a JSON array of at most eight sequence definitions.");
        patch.sequences = value;
      }
      await onSave(detector, patch);
    } catch (cause) { setError((cause as Error).message); }
  }
  return <article className="log-record">
    <header><h3>{definition.name || definition.type}</h3><span className={`log-status ${enabled ? "" : "log-warning"}`}>{detector.state}</span></header>
    <p className="measurement-copy">{definition.type} detector · groups by {definition.group_by?.length ? definition.group_by.join(", ") : "configured event identities"}</p>
    {canConfigure ? <form className="log-field-grid" onSubmit={async event => { event.preventDefault(); await save(); }}>
      {numeric && <label>Robust threshold<input type="number" step="0.1" min="0.1" max="100" value={threshold} onChange={event => setThreshold(event.target.value)} required /></label>}
      <label>Observation window · seconds<input type="number" min="10" max="86400" value={window} onChange={event => setWindow(event.target.value)} required /></label>
      <label>Minimum retained samples<input type="number" min="2" max="720" value={minSamples} onChange={event => setMinSamples(event.target.value)} required /></label>
      <label>History validity · seconds<input type="number" min="0" max="2678400" value={learning} onChange={event => setLearning(event.target.value)} required /></label>
      <label>Paging cooldown · seconds<input type="number" min="0" max="86400" value={cooldown} onChange={event => setCooldown(event.target.value)} required /></label>
      {baseline && <label>Baseline updates<select value={update} onChange={event => setUpdate(event.target.value)}><option value="rolling">Rolling prior observations</option><option value="frozen">Freeze after readiness</option></select></label>}
      {definition.type === "frequency" && <label>Minimum repeated events<input type="number" min="2" max="50000" value={minimum} onChange={event => setMinimum(event.target.value)} required /></label>}
      {definition.type === "novelty" && <>
        <label>Minimum template events<input type="number" min="1" max="50000" value={minimum} onChange={event => setMinimum(event.target.value)} required /></label>
        <label>Rare template share<input type="number" min="0.000001" max="1" step="any" value={rareShare} onChange={event => setRareShare(event.target.value)} required /></label>
        <label>Excluded templates · one literal per line<textarea value={excluded} rows={4} onChange={event => setExcluded(event.target.value)} /></label>
        <p className="measurement-copy">Novelty compares unseen templates and rare template frequency. Minimum events and rare share control sensitivity; exclusions retain observations while omitting detections.</p>
      </>}
      {definition.type === "sequence" && <label>Sequence definitions · JSON<textarea className="log-code-editor" rows={10} value={sequences} onChange={event => setSequences(event.target.value)} spellCheck={false} /><span>Each definition supports a total window, per-event gap, minimum occurrences and identity_fields: user_name, source_ip or source_id. Missing required identity abstains. An empty array uses the built-in definitions.</span></label>}
      {definition.type === "behavioral" && <p className="measurement-copy">Compares source IPs, observed UTC hours and privilege actions with retained user history. These are explicit identity checks; a robust numeric threshold does not adjust their sensitivity.</p>}
      {error && <p className="error-banner" role="alert">{error}</p>}
      <div className="log-actions">
        <button className="button secondary" disabled={busy} type="submit">Save configuration</button>
        <button className="button primary" type="button" disabled={busy} onClick={() => save(enabled ? "disabled" : "enabled")}>{enabled ? "Disable detector" : "Enable detector"}</button>
      </div>
    </form> : <dl className="log-inline-facts">
      {numeric && <div><dt>Threshold</dt><dd className="numeric-value">{num(definition.threshold)}</dd></div>}
      <div><dt>Window</dt><dd className="numeric-value">{definition.window_seconds}s</dd></div>
      <div><dt>Min samples</dt><dd className="numeric-value">{definition.min_samples}</dd></div>
      <div><dt>Paging cooldown</dt><dd className="numeric-value">{definition.cooldown_seconds ?? 0}s</dd></div>
      {definition.type === "novelty" && <><div><dt>Minimum template events</dt><dd>{definition.novelty_min_count || 1}</dd></div><div><dt>Rare share</dt><dd>{definition.rare_share || 0.02}</dd></div></>}
    </dl>}
    <p className="measurement-copy">Changes require the current configuration version and are audited. Cooldown retains deviations and suppresses repeat paging; a new critical deviation can escalate a warning.</p>
  </article>;
}

export function TemplateTable({ templates }: { templates: LogTemplate[] }) {
  if (!templates.length) return <p className="log-empty">No templates recorded. Templates are extracted from retained events during detector evaluation.</p>;
  return <div className="table-scroll log-table-scroll" tabIndex={0} role="region" aria-label="Extracted log templates"><table className="log-events-table"><thead><tr><th scope="col">Template</th><th scope="col">Application</th><th scope="col">Source type</th><th scope="col" className="numeric-value">Events · last evaluated window</th><th scope="col">First seen</th><th scope="col">Last seen</th></tr></thead><tbody>{templates.map(row => <tr key={row.id}><td><code>{row.definition?.template || ""}</code></td><td>{row.definition?.application || "Unknown"}</td><td>{row.definition?.source_type || "Unknown"}</td><td className="numeric-value">{num(row.count, 0)}{!row.definition?.namespace && <span> · legacy count scope unverified</span>}</td><td>{row.first_seen ? dateLabel(row.first_seen, true) : "Unknown"}</td><td>{row.last_seen ? dateLabel(row.last_seen, true) : "Unknown"}</td></tr>)}</tbody></table></div>;
}

export function InvestigationList({ investigations }: { investigations: Investigation[] }) {
  if (!investigations.length) return <p className="log-empty">No anomaly investigations. Open one from an anomaly or wait for identity-backed cross-source correlation.</p>;
  return <div className="log-record-list">{investigations.map(row => <article className="log-record" key={row.id}>
    <header><h3>{row.state === "correlated" ? "Correlated anomalies" : "Operator investigation"}</h3><span className="log-status">{row.state}</span></header>
    <p>{row.rationale || row.explanation}</p>
    <dl className="log-inline-facts">
      <div><dt>Investigation</dt><dd><code>{row.id}</code></dd></div>
      <div><dt>Anomaly</dt><dd><code>{row.anomaly_id}</code></dd></div>
      <div><dt>Owner</dt><dd>{row.owner_id}</dd></div>
      {row.assets?.length ? <div><dt>Assets</dt><dd>{row.assets.join(", ")}</dd></div> : null}
      {row.users?.length ? <div><dt>Users</dt><dd>{row.users.join(", ")}</dd></div> : null}
      <div><dt>Opened</dt><dd>{dateLabel(row.created_at, true)}</dd></div>
    </dl>
    {!!row.event_ids?.length && <p className="measurement-copy">Supporting event references: <code>{row.event_ids.join(", ")}</code></p>}
  </article>)}</div>;
}
