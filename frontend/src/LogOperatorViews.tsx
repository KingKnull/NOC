import { useEffect, useRef, useState } from "react";
import { dateLabel, request } from "./api";
import type { LogEvent } from "./LogIntelligence";

export function pivotField(field: string): string | null {
  if (field.startsWith("structured.") && /^[A-Za-z][A-Za-z0-9_.-]{0,63}$/.test(field.slice(11))) return `structured_fields.${field.slice(11)}`;
  return ["hostname", "source_id", "source_name", "severity", "event_category", "event_action", "event_outcome", "application", "user_name", "source_ip", "destination_ip", "service", "asset_id", "parser_name", "parse_status", "process_id", "process_name", "site", "timestamp", "received_timestamp", "message"].includes(field) ? field : null;
}
const field = (key: string, value: string) => `${key}:${JSON.stringify(value)}`;
export function surroundingQuery(event: LogEvent) {
  const at = Date.parse(event.timestamp);
  if (!Number.isFinite(at) || !event.hostname || !event.source_id) return null;
  return { q: `${field("hostname", event.hostname)} AND ${field("source_id", event.source_id)}`, from: new Date(at - 5000).toISOString(), to: new Date(at + 5001).toISOString() };
}
export function sessionQuery(event: LogEvent) {
  if (!event.hostname || !event.source_id) return null;
  const f = event.structured_fields || {};
  const pid = event.process_id || String(f.pid || f.PROCESS_ID || f._PID || "");
  const session = ["session_id", "session", "_SYSTEMD_SESSION"].find(key => typeof f[key] === "string" && f[key]);
  const terms = pid ? [field("process_id", pid), ...["pid", "ppid", "parent_pid", "_PID"].map(key => field(`structured_fields.${key}`, pid))] : [];
  if (session) terms.push(field(`structured_fields.${session}`, String(f[session])));
  return terms.length ? `${field("hostname", event.hostname)} AND ${field("source_id", event.source_id)} AND (${terms.join(" OR ")})` : null;
}

export type TailSnapshot = { events: LogEvent[]; as_of: string; complete: boolean; overflow: boolean; limit: number; query: { q: string; hours: number; case_sensitive: boolean } };
export function validTailSnapshot(value: TailSnapshot, query: string, hours: number, caseSensitive: boolean) {
  return value?.query?.q === query && value.query.hours === hours && value.query.case_sensitive === caseSensitive && value.limit === 100 && typeof value.overflow === "boolean" && typeof value.complete === "boolean" && Number.isFinite(Date.parse(value.as_of)) && Array.isArray(value.events) && value.events.length <= 100 && value.events.every(e => !!e && typeof e.event_id === "string" && !!e.event_id && typeof e.message === "string" && !!e.structured_fields && typeof e.structured_fields === "object" && !Array.isArray(e.structured_fields) && Number.isFinite(Date.parse(e.timestamp))) && new Set(value.events.map(e => e.event_id)).size === value.events.length;
}
export function observedTailRate(previous: TailSnapshot | undefined, next: TailSnapshot) {
  if (!previous || previous.query.q !== next.query.q || previous.query.hours !== next.query.hours || previous.query.case_sensitive !== next.query.case_sensitive) return undefined;
  const seconds = (Date.parse(next.as_of) - Date.parse(previous.as_of)) / 1000;
  if (!Number.isFinite(seconds) || seconds <= 0) return undefined;
  const ids = new Set(previous.events.map(e => e.event_id));
  return next.events.filter(e => !ids.has(e.event_id)).length / seconds;
}
export function useLogTail(root: string, enabled: boolean, parameters: string, options: { paused?: boolean; pauseOnCritical?: boolean; onCritical?: () => void } = {}) {
  const p = new URLSearchParams(parameters), query = p.get("q") || "", hours = Math.round((Date.parse(p.get("to") || "") - Date.parse(p.get("from") || "")) / 3600000), sensitive = p.get("case_sensitive") === "true";
  const key = `${root}:${query}:${hours}:${sensitive}`;
  const [state, setState] = useState<{ key: string; data?: TailSnapshot; status: string; rate?: number; error?: string }>({ key: "", status: "Stopped" });
  const previous = useRef<{ key: string; data?: TailSnapshot }>({ key: "" });
  const criticalIDs = useRef<{ key: string; ids: Set<string> }>({ key: "", ids: new Set() });
  const { paused = false, pauseOnCritical = false, onCritical } = options;
  useEffect(() => {
    if (!enabled || paused || !Number.isInteger(hours) || hours < 1 || hours > 744) return;
    if (previous.current.key !== key) previous.current = { key };
    if (criticalIDs.current.key !== key) criticalIDs.current = { key, ids: new Set() };
    let source: EventSource | null = null, timer: ReturnType<typeof setTimeout> | undefined, stopped = false, attempts = 0;
    function connect() {
      setState({ key, status: attempts ? "Reconnecting…" : "Connecting…" });
      source = new EventSource(`${root}/tail?${new URLSearchParams({ q: query, hours: String(hours), case_sensitive: String(sensitive) })}`);
      source.addEventListener("snapshot", event => {
        if (stopped) return;
        try {
          const data: TailSnapshot = JSON.parse((event as MessageEvent).data);
          if (!validTailSnapshot(data, query, hours, sensitive)) throw new Error();
          const rate = observedTailRate(previous.current.data, data);
          previous.current = { key, data };
          const critical = data.events.filter(e => ["emergency", "alert", "critical"].includes(e.severity?.toLowerCase()));
          const newCritical = critical.some(e => !criticalIDs.current.ids.has(e.event_id));
          criticalIDs.current.ids = new Set(critical.map(e => e.event_id));
          attempts = 0; setState({ key, data, rate, status: "Streaming" });
          if (pauseOnCritical && newCritical) { source?.close(); onCritical?.(); }
        } catch { source?.close(); setState({ key, status: "Invalid stream evidence; run the query again." }); }
      });
      source.addEventListener("failure", event => {
        if (stopped) return;
        source?.close();
        try {
          const value = JSON.parse((event as MessageEvent).data);
          if (typeof value.message !== "string" || typeof value.retryable !== "boolean" || !["access_changed", "log_query_unavailable"].includes(value.code)) throw new Error();
          setState({ key, status: value.retryable ? "Disconnected · retrying" : "Access changed", error: value.message });
          previous.current = { key };
          if (value.retryable) timer = setTimeout(connect, Math.min(30000, 3000 * 2 ** Math.min(attempts++, 4)));
          else stopped = true;
        } catch { stopped = true; setState({ key, status: "Invalid stream failure evidence; reload the workspace." }); }
      });
      source.onerror = () => {
        source?.close(); if (stopped) return;
        setState({ key, status: "Disconnected · retrying" });
        timer = setTimeout(connect, Math.min(30000, 3000 * 2 ** Math.min(attempts++, 4)));
      };
    }
    connect();
    return () => { stopped = true; source?.close(); clearTimeout(timer); };
  }, [root, enabled, paused, pauseOnCritical, onCritical, key, query, hours, sensitive]);
  return enabled && state.key === key ? { ...state, status: paused ? "Paused" : state.status } : { key, status: "Stopped", data: undefined, rate: undefined, error: undefined };
}

type Patterns = { items: { id: string; template: string; application: string; count: number; rarity_bits: number; event_ids: string[]; timeline: number[] }[]; examined: number; complete: boolean; as_of: string; query: { q: string; from: string; to: string; as_of: string; case_sensitive: boolean }; method: string };
export function LogPatterns({ root, parameters, onOpen }: { root: string; parameters: string; onOpen: (id: string) => void }) {
  const [state, setState] = useState<{ key: string; data?: Patterns; error?: string }>({ key: "" }), [common, setCommon] = useState(false), [page, setPage] = useState(0);
  useEffect(() => {
    const abort = new AbortController(); setState({ key: parameters }); setPage(0);
    request<Patterns>(`${root}/patterns?${parameters}`, { signal: abort.signal }).then(data => {
      const p = new URLSearchParams(parameters), q = data.query;
      if (!q || q.q !== p.get("q") || Date.parse(q.from) !== Date.parse(p.get("from") || "") || Date.parse(q.to) !== Date.parse(p.get("to") || "") || Date.parse(q.as_of) !== Date.parse(p.get("as_of") || "") || q.case_sensitive !== (p.get("case_sensitive") === "true") || data.method !== "fixed_lexical_fingerprint_v1" || !Array.isArray(data.items) || !Number.isInteger(data.examined) || data.examined < 0 || data.examined > 5000 || data.items.reduce((n,row) => n + row.count,0) !== data.examined || data.items.some(row => !Number.isInteger(row.count) || row.count < 1 || !Number.isFinite(row.rarity_bits) || row.timeline.length !== 24 || row.timeline.some(n => !Number.isInteger(n) || n < 0))) throw new Error("Pattern evidence does not match this query snapshot.");
      if (!abort.signal.aborted) setState({ key: parameters, data });
    }).catch((error: Error) => { if (!abort.signal.aborted) setState({ key: parameters, error: error.message }); });
    return () => abort.abort();
  }, [root, parameters]);
  const data = state.key === parameters ? state.data : undefined;
  if (!data) return <p role={state.error ? "alert" : "status"}>{state.error || "Fingerprinting indexed events…"}</p>;
  const items = [...data.items].sort((a,b) => common ? b.count - a.count : a.count - b.count);
  return <section className="log-patterns"><header><h3>Structural patterns</h3><label>Sort patterns<select value={String(common)} onChange={e => { setCommon(e.target.value === "true"); setPage(0); }}><option value="false">Rarest first</option><option value="true">Most common first</option></select></label></header><p className="measurement-copy">{data.examined.toLocaleString()} unique events examined · {data.complete ? "Full query examined" : "Scan limited to 5,000 events; frequencies describe this subset"}. Rarity = −log₂(frequency); no historical anomaly baseline.</p>
    <div className="log-table-scroll"><table><thead><tr><th>Template / application</th><th className="numeric-value">Events</th><th className="numeric-value">Frequency</th><th className="numeric-value">Rarity (bits)</th><th>Volume in query interval</th></tr></thead><tbody>{items.slice(page * 20, page * 20 + 20).map(row => <tr key={row.id}><td><button className="log-message-button" type="button" onClick={() => onOpen(row.event_ids[0])}>{row.template || "Empty message"}</button><small>{row.application || "Unknown application"}</small></td><td className="numeric-value">{row.count}</td><td className="numeric-value">{(row.count / Math.max(1, data.examined) * 100).toFixed(2)}%</td><td className="numeric-value">{row.rarity_bits.toFixed(2)}</td><td><svg className="pattern-sparkline" viewBox="0 0 120 28" role="img" aria-label={`${row.count} events in 24 time buckets`}><polyline points={row.timeline.map((n,i) => `${i * 120 / 23},${26 - n / Math.max(1, ...row.timeline) * 24}`).join(" ")} /></svg></td></tr>)}</tbody></table></div>
    {!items.length && <p role="status">No patterns match this interval. Broaden the query or choose an active source below.</p>}
    {items.length > 20 && <div className="log-pagination"><button className="button subtle" disabled={!page} onClick={() => setPage(p => p - 1)}>Previous patterns</button><span>{page + 1} / {Math.ceil(items.length / 20)}</span><button className="button subtle" disabled={(page + 1) * 20 >= items.length} onClick={() => setPage(p => p + 1)}>Next patterns</button></div>}
  </section>;
}

export function LogContextEvents({ path, label, onOpen }: { path: string; label: string; onOpen: (id: string) => void }) {
  const [state, setState] = useState<{ path: string; events?: LogEvent[]; complete?: boolean; error?: string }>({ path: "" });
  useEffect(() => {
    const abort = new AbortController(); setState({ path });
    request<{ events: LogEvent[]; complete: boolean; next_cursor?: string }>(path, { signal: abort.signal }).then(value => {
      if (!Array.isArray(value.events) || value.events.length > 100 || value.events.some(e => !e.event_id || typeof e.message !== "string")) throw new Error("Context search returned malformed events.");
      if (!abort.signal.aborted) setState({ path, events: value.events, complete: value.complete && !value.next_cursor });
    }).catch((error: Error) => { if (!abort.signal.aborted) setState({ path, error: error.message }); });
    return () => abort.abort();
  }, [path]);
  return <section className="log-context-events"><h3>{label}</h3><p className="measurement-copy">Host and source scoped · up to 100 events. PID reuse and missing parent/session fields can leave links ambiguous. Chronology does not prove causality.</p>{state.path !== path || !state.events ? <p role={state.error ? "alert" : "status"}>{state.error || "Reading related events…"}</p> : <><p>{state.complete ? "Complete interval" : "Partial interval; narrow the main time range"}</p><ol>{[...state.events].sort((a,b) => Date.parse(a.timestamp) - Date.parse(b.timestamp)).map(e => <li key={e.event_id}><time>{dateLabel(e.timestamp, true)}</time><span className="log-context-pid">PID {e.process_id || String(e.structured_fields?.pid || "unknown")} ← parent {String(e.structured_fields?.ppid || e.structured_fields?.parent_pid || "unknown")}</span><button type="button" className="log-message-button" onClick={() => onOpen(e.event_id)}>{e.message}</button></li>)}</ol>{!state.events.length && <p>No related events were returned.</p>}</>}</section>;
}
