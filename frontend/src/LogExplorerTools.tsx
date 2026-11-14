import { useId, useRef, useState } from "react";
import { dateLabel } from "./api";
import type { LogAnalytics, LogEvent } from "./LogIntelligence";

export const defaultLogColumns = ["timestamp", "severity", "hostname", "message"];
export const normalizedLogFields = ["timestamp", "received_timestamp", "severity", "hostname", "source_name", "source_id", "source_ip", "destination_ip", "message", "application", "service", "site", "asset_id", "parser_name", "parse_status", "event_category", "event_action", "event_outcome", "user_name"];
export function logFieldValue(event: LogEvent, field: string): unknown {
  return field.startsWith("structured.") ? event.structured_fields?.[field.slice(11)] : event[field as keyof LogEvent];
}
export function logCell(value: unknown): string {
  if (value === undefined || value === null || value === "") return "—";
  const text = typeof value === "object" ? JSON.stringify(value) : String(value);
  return text.length > 512 ? `${text.slice(0, 512)}…` : text;
}
export function observedLogFields(events: LogEvent[]): string[] {
  return [...normalizedLogFields, ...Array.from(new Set(events.flatMap((event) => Object.keys(event.structured_fields || {}).slice(0, 256)))).sort().slice(0, 256).map((field) => `structured.${field}`)];
}
export function pageFieldStats(events: LogEvent[], field: string) {
  const values = new Map<string, number>(); let present = 0;
  for (const event of events) {
    const value = logFieldValue(event, field);
    if (value === undefined || value === null || value === "") continue;
    present++; const key = typeof value === "object" ? JSON.stringify(value) : String(value); values.set(key, (values.get(key) || 0) + 1);
  }
  return { present, values: [...values].sort((a,b) => b[1]-a[1] || a[0].localeCompare(b[0])).slice(0, 8) };
}
export function LogFieldBrowser({ events, columns, onColumns }: { events: LogEvent[]; columns: string[]; onColumns: (columns: string[]) => void }) {
  const [search, setSearch] = useState(""), [focused, setFocused] = useState("message");
  const fields = Array.from(new Set([...observedLogFields(events), ...columns]));
  const stats = pageFieldStats(events, focused);
  return <aside className="log-field-browser" aria-label="Log fields"><header><h3>Fields</h3><span>{fields.length}</span></header><label>Search field names<input type="search" value={search} maxLength={256} onChange={(e) => setSearch(e.target.value)} /></label><p className="measurement-copy">Normalized fields and fields observed on this page. Select up to 10 columns.</p><div className="log-field-list">{fields.filter((field) => field.toLowerCase().includes(search.toLowerCase())).map((field) => <div key={field}><input type="checkbox" aria-label={`Column ${field}`} checked={columns.includes(field)} disabled={!columns.includes(field) && columns.length >= 10 || columns.includes(field) && columns.length === 1} onChange={() => onColumns(columns.includes(field) ? columns.filter((item) => item !== field) : [...columns, field])} /><button type="button" aria-pressed={focused === field} onClick={() => setFocused(field)} title={field}>{field}</button></div>)}</div><button type="button" className="button subtle" onClick={() => onColumns(defaultLogColumns)}>Reset columns</button><details open className="log-field-stats"><summary>Page field statistics</summary><strong>{focused}</strong><p>{stats.present} of {events.length} page events contain a value.</p><ol>{stats.values.map(([value,count]) => <li key={value}><code>{logCell(value)}</code><span>{count}</span></li>)}</ol><p className="measurement-copy">Values are clipped for display. Counts describe this returned page only.</p></details></aside>;
}

type AnalyticsQuery = { q: string; from: string; to: string; as_of: string; case_sensitive: boolean; bucket_seconds: number };
export function explorerAnalyticsMatches(value: LogAnalytics & { query?: AnalyticsQuery }, params: URLSearchParams) {
  const q = value.query;
  if (!q || !value.complete || q.q !== params.get("q") || Date.parse(q.from) !== Date.parse(params.get("from") || "") || Date.parse(q.to) !== Date.parse(params.get("to") || "") || Date.parse(q.as_of) !== Date.parse(params.get("as_of") || "") || Date.parse(value.as_of) !== Date.parse(q.as_of) || q.case_sensitive !== (params.get("case_sensitive") === "true") || !Number.isInteger(q.bucket_seconds) || q.bucket_seconds < 60 || q.bucket_seconds > 86400 || !Array.isArray(value.timeline) || !Number.isSafeInteger(value.total_events) || value.total_events < 0) return false;
  const step=q.bucket_seconds*1000, start=Math.floor(Date.parse(q.from)/step)*step, end=Date.parse(q.to), clocks=new Set<number>();
  let total=0;
  for(const bucket of value.timeline){const at=Date.parse(bucket.timestamp);if(!Number.isFinite(at)||at<start||at>=end||at%step!==0||clocks.has(at)||!Number.isSafeInteger(bucket.count)||bucket.count<0)return false;clocks.add(at);total+=bucket.count;}
  return total===value.total_events;
}
export function logHistogramBins(timeline: LogAnalytics["timeline"], from: string, to: string, seconds: number) {
  const step = seconds*1000, start = Math.floor(Date.parse(from)/step)*step, end = Date.parse(to);
  if (!Number.isFinite(start) || !Number.isFinite(end) || step < 60000 || Math.ceil((end-start)/step) > 482) return [];
  const counts = new Map(timeline.map((row) => [Date.parse(row.timestamp), row.count]));
  return Array.from({length: Math.ceil((end-start)/step)}, (_, i) => ({start: Math.max(start+i*step, Date.parse(from)), end: Math.min(start+(i+1)*step,end), count: counts.get(start+i*step) || 0}));
}
export function ExplorerHistogram({ analytics, onInterval }: { analytics: LogAnalytics & {query: AnalyticsQuery}; onInterval: (from: string, to: string) => void }) {
  const id = useId(), drag = useRef<number | null>(null), [selection, setSelection] = useState<[number,number] | null>(null);
  const bins = logHistogramBins(analytics.timeline, analytics.query.from, analytics.query.to, analytics.query.bucket_seconds);
  const peak = Math.max(1,...bins.map((bin) => bin.count));
  function apply(a: number, b: number) { const low=Math.min(a,b), high=Math.max(a,b); if (bins[low] && bins[high]) onInterval(new Date(bins[low].start).toISOString(),new Date(bins[high].end).toISOString()); }
  function index(event: React.PointerEvent<SVGSVGElement>) { const bounds=event.currentTarget.getBoundingClientRect(); return Math.min(bins.length-1,Math.max(0,Math.floor((event.clientX-bounds.left)/bounds.width*bins.length))); }
  return <section className="log-query-histogram"><header><h3>Matching event volume</h3><span>{analytics.total_events.toLocaleString()} events · {analytics.query.bucket_seconds}s buckets</span></header><svg viewBox="0 0 720 112" role="img" aria-labelledby={id} style={{touchAction:"pan-y"}} onPointerDown={(e) => {if (!bins.length) return; drag.current=index(e);setSelection([drag.current,drag.current]);e.currentTarget.setPointerCapture(e.pointerId);}} onPointerMove={(e) => {if (drag.current !== null) setSelection([drag.current,index(e)]);}} onPointerUp={(e) => {if (drag.current !== null) apply(drag.current,index(e));drag.current=null;setSelection(null);}} onPointerCancel={() => {drag.current=null;setSelection(null);}}><title id={id}>Query-bound event volume. Click or drag to narrow time; equivalent interval buttons are below.</title>{bins.map((bin,i) => <rect key={bin.start} x={i*720/bins.length} y={108-bin.count/peak*100} width={Math.max(.5,720/bins.length-1)} height={Math.max(1,bin.count/peak*100)}><title>{dateLabel(new Date(bin.start).toISOString(),true)}: {bin.count}</title></rect>)}{selection && <rect className="histogram-selection" x={Math.min(...selection)*720/bins.length} y={0} width={(Math.abs(selection[1]-selection[0])+1)*720/bins.length} height={112} />}</svg><p className="measurement-copy">{dateLabel(analytics.query.from,true)} → {dateLabel(analytics.query.to,true)} · Indexed snapshot {dateLabel(analytics.as_of,true)}. Click or drag to narrow.</p><details><summary>Select interval or read volume as a table</summary><div className="histogram-table"><table><thead><tr><th>Start</th><th>End</th><th>Events</th><th>Investigate</th></tr></thead><tbody>{bins.map((bin,i) => <tr key={bin.start}><td>{dateLabel(new Date(bin.start).toISOString(),true)}</td><td>{dateLabel(new Date(bin.end).toISOString(),true)}</td><td>{bin.count}</td><td><button type="button" className="button subtle" onClick={() => apply(i,i)}>Use interval</button></td></tr>)}</tbody></table></div></details></section>;
}
