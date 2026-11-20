import { useEffect, useState } from "react";
import { CopyField } from "./CopyField";
import { dateLabel, request } from "./api";
import { logFieldValue, normalizedLogFields } from "./LogExplorerTools";
import { pivotField } from "./LogOperatorViews";
import type { LogEvent } from "./LogIntelligence";

export function eventFieldRows(event: LogEvent) {
  return [...normalizedLogFields, ...Object.keys(event.structured_fields || {}).slice(0, 256).sort().map(key => `structured.${key}`)]
    .map(field => ({ field, value: logFieldValue(event, field) }))
    .filter(row => row.value !== undefined && row.value !== null && row.value !== "");
}
export function fieldQuery(field: string, value: unknown, exclude = false) {
  const key = pivotField(field);
  if (!key || !["string", "number", "boolean"].includes(typeof value)) return null;
  const text = String(value);
  if (!text || text.length > 1024) return null;
  return `${exclude ? "NOT " : ""}${key}:${JSON.stringify(text)}`;
}
export function eventCorrelations(event: LogEvent) {
  const structured = event.structured_fields || {};
  const rows = [
    ...["trace_id", "trace.id", "traceId", "span_id", "span.id", "container_id", "container.id", "kubernetes.pod.uid", "uid", "community_id"].map(key => ({ field: `structured.${key}`, value: structured[key] })),
    ...["asset_id", "hostname", "process_id", "user_name", "source_ip", "destination_ip"].map(key => ({ field: key, value: logFieldValue(event, key) })),
  ];
  return rows.flatMap(row => {
    let query = fieldQuery(row.field, row.value);
    if (!query) return [];
    // PIDs are host/source-local and reusable. Never correlate the whole estate
    // by an unscoped PID. Shared trace/network IDs may span multiple sources.
    if (row.field === "process_id") {
      if (!event.hostname || !event.source_id) return [];
      query = `${fieldQuery("hostname", event.hostname)} AND ${fieldQuery("source_id", event.source_id)} AND ${query}`;
    }
    return [{ ...row, query }];
  });
}

export function LogEventFields({ event, onQuery, onCorrelate, onOpenAsset }: { event: LogEvent; onQuery: (query: string) => void; onCorrelate: (query: string, label: string) => void; onOpenAsset?: (id: string) => void }) {
  const [search, setSearch] = useState("");
  return <>
    {event.asset_id && onOpenAsset && <button type="button" className="button secondary" onClick={() => onOpenAsset(event.asset_id!)}>Open associated asset</button>}
    <details><summary>Normalized event JSON</summary><CopyField value={JSON.stringify(event, null, 2)} label="normalized event JSON"><span>Copy normalized JSON</span></CopyField><pre className="table-scroll" tabIndex={0} role="region" aria-label="Normalized event JSON">{JSON.stringify(event, null, 2)}</pre></details>
    <details open className="log-extracted-fields"><summary>Extracted fields and pivots</summary><label>Find event field<input type="search" value={search} maxLength={96} onChange={e => setSearch(e.target.value)} /></label>
      <dl>{eventFieldRows(event).filter(row => row.field.toLowerCase().includes(search.toLowerCase())).map(({ field, value }) => {
        const query = fieldQuery(field, value), excluded = fieldQuery(field, value, true);
        const display = typeof value === "object" ? JSON.stringify(value, null, 2) : String(value);
        return <div key={field}><dt><code>{field}</code></dt><dd><CopyField value={display} label={`event field ${field}`}><span className="sr-only">Copy field value</span></CopyField><code className="log-field-value">{display}</code>{query && excluded && <span className="log-field-actions"><button type="button" className="button subtle" aria-label={`Include event field ${field}`} onClick={() => onQuery(query)}>Include</button><button type="button" className="button subtle" aria-label={`Exclude event field ${field}`} onClick={() => onQuery(excluded)}>Exclude</button></span>}</dd></div>;
      })}</dl>
    </details>
    <section className="log-correlation-pivots"><h3>Related logs by recorded identity</h3>{eventCorrelations(event).map(row => <button type="button" key={row.field} className="button secondary" onClick={() => onCorrelate(row.query, `Related logs · ${row.field}`)}>{row.field}: {String(row.value)}</button>)}<p className="measurement-copy">Links use the applied time window. Shared identifiers support investigation; they do not prove causality. Trace pivots search stored log fields.</p></section>
  </>;
}

type Relation = { id: string; rule_name: string; severity: string; state: string; timestamp: string; alert_id?: string; incident_id?: string };
export function LogEventRelations({ root, eventID, onOpenAlert, onOpenIncident }: { root: string; eventID: string; onOpenAlert?: (id: string) => void; onOpenIncident?: (id: string) => void }) {
  const [state, setState] = useState<{ key: string; items?: Relation[]; more?: boolean; error?: string }>({ key: "" });
  const key = `${root}:${eventID}`;
  useEffect(() => {
    const abort = new AbortController(); setState({ key });
    request<{ items: Relation[]; next_cursor?: string }>(`${root}/events/${encodeURIComponent(eventID)}/relations`, { signal: abort.signal }).then(data => {
      if (!Array.isArray(data.items) || data.items.length > 100 || data.items.some(item => !item || typeof item.id !== "string" || typeof item.rule_name !== "string")) throw new Error("Malformed event relation evidence.");
      if (!abort.signal.aborted) setState({ key, items: data.items, more: !!data.next_cursor });
    }).catch((error: Error) => { if (!abort.signal.aborted) setState({ key, error: error.message }); });
    return () => abort.abort();
  }, [root, eventID, key]);
  const current = state.key === key ? state : { key };
  return <section className="log-event-relations"><h3>Related detections and alerts</h3>{!current.items ? <p role={current.error ? "alert" : "status"}>{current.error || "Reading authorized event links…"}</p> : <>{!current.items.length && <p>No retained rule detection references this exact event in your current scope.</p>}{current.items.map(item => <article key={item.id}><strong>{item.rule_name}</strong><p>{item.severity} · {item.state} · {dateLabel(item.timestamp, true)}</p><div className="log-actions">{item.alert_id && onOpenAlert && <button type="button" className="button secondary" onClick={() => onOpenAlert(item.alert_id!)}>Open related alert</button>}{item.incident_id && onOpenIncident && <button type="button" className="button secondary" onClick={() => onOpenIncident(item.incident_id!)}>Open related incident</button>}</div></article>)}{current.more && <p>First 100 references shown; more retained detections exist.</p>}</>}</section>;
}
