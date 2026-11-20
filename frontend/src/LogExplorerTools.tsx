import { useEffect, useId, useRef, useState } from "react";
import { dateLabel } from "./api";
import type { LogAnalytics, LogEvent } from "./LogIntelligence";
import { pivotField } from "./LogOperatorViews";

export const defaultLogColumns = ["timestamp", "severity", "hostname", "message"];
export const normalizedLogFields = ["timestamp", "received_timestamp", "severity", "hostname", "source_name", "source_id", "source_ip", "destination_ip", "message", "application", "process_id", "process_name", "service", "site", "asset_id", "parser_name", "parse_status", "event_category", "event_action", "event_outcome", "user_name"];
export function logFieldValue(event: LogEvent, field: string): unknown {
  return field.startsWith("structured.") ? event.structured_fields?.[field.slice(11)] : event[field as keyof LogEvent];
}
export function logCell(value: unknown): string {
  if (value === undefined || value === null || value === "") return "—";
  const text = typeof value === "object" ? JSON.stringify(value) : String(value);
  return text.length > 512 ? `${text.slice(0, 512)}…` : text;
}
// Preserve path tokens as a unit while letting surrounding log prose wrap.
export function LogText({ value }: { value: string }) {
  return <>{value.split(/((?:[A-Za-z]:\\|\.{0,2}\/)[^\s<>]+)/g).map((part, index) => index % 2 ? <span key={index} className="log-path-token">{part}</span> : part)}</>;
}
export function logPageQuality(events: LogEvent[]) {
  return {
    unknownSeverity: events.filter(event => !event.severity || event.severity.toLowerCase() === "unknown").length,
    unparsed: events.filter(event => event.parse_status === "unparsed").length,
    failed: events.filter(event => event.parse_status === "failed").length,
  };
}
export function logSeverityExplanation(event: LogEvent): string {
  if (event.severity && event.severity.toLowerCase() !== "unknown") return `Observed severity: ${event.severity}. Severity and parse status are separate fields.`;
  if (event.parse_status === "parsed") return "Severity unavailable: parsing succeeded, but this record supplied no supported severity.";
  if (event.parse_status === "unparsed") return "Severity unavailable: this record is retained as plain text; no supported severity was extracted.";
  if (event.parse_status === "failed") return "Severity unavailable: parsing failed; the retained message remains searchable.";
  return "Severity unavailable: no supported severity was supplied. Parse status is also unavailable.";
}
export function LogFieldAvailability({ events, live = false, onFilter }: { events: LogEvent[]; live?: boolean; onFilter: (field: string, value: string) => void }) {
  const quality = logPageQuality(events);
  if (!events.length) return null;
  if (!quality.unknownSeverity && !quality.unparsed && !quality.failed) return <span className="log-parsing-chip" role="status" title={`Among ${events.length.toLocaleString()} displayed events; not installation totals.`}>{events.every(event => event.parse_status === "parsed") ? "✓ All events parsed" : "Parse status unavailable"}</span>;
  return <section className="log-card log-field-availability" aria-label="Displayed log field availability"><h2>Field availability</h2>
    <p className="measurement-copy">Among {events.length.toLocaleString()} events displayed in {live ? "this live view" : "this page"}: {quality.unknownSeverity.toLocaleString()} with unknown severity · {quality.unparsed.toLocaleString()} unparsed · {quality.failed.toLocaleString()} failed parses. These counts describe displayed events, not installation totals.</p>
    {(quality.unknownSeverity > 0 || quality.unparsed > 0 || quality.failed > 0) && <p className="measurement-copy">Unknown severity means no supported severity was extracted. It does not mean parsing failed or the event is harmless. Plain-text/unparsed records keep their messages; host and application fields may be unavailable. A parsed event may also omit severity.</p>}
    <div className="log-actions"><button type="button" className="button secondary" onClick={() => onFilter("severity", "unknown")}>Filter unknown severity</button><button type="button" className="button secondary" onClick={() => onFilter("parse_status", "unparsed")}>Filter unparsed events</button><button type="button" className="button secondary" onClick={() => onFilter("parse_status", "failed")}>Filter failed parses</button></div>
  </section>;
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
export function logFieldKind(events: LogEvent[], field: string) {
  const value = events.map(e => logFieldValue(e,field)).find(v => v !== null && v !== undefined && v !== "");
  if (typeof value === "number") return { icon: "#", label: "Number" };
  if (field === "timestamp" || field === "received_timestamp") return { icon: "◷", label: "Timestamp" };
  if (field.includes("ip")) return { icon: "@", label: "IP address" };
  return { icon: "t", label: typeof value === "object" ? "Structured value" : "Text" };
}
function FieldDistributionValue({ value, count, present, field, enabled, onFilter }: { value: string; count: number; present: number; field: string; enabled: boolean; onFilter?: (field: string, value: string) => void }) {
  const [expanded, setExpanded] = useState(false), [clipped, setClipped] = useState(false);
  const content = useRef<HTMLElement>(null), id = useId();
  useEffect(() => {
    const node = content.current;
    if (!node || expanded) return;
    const measure = () => setClipped(node.scrollHeight > node.clientHeight + 1 || node.scrollWidth > node.clientWidth + 1);
    measure();
    const observer = new ResizeObserver(measure); observer.observe(node);
    return () => observer.disconnect();
  }, [value, expanded]);
  return <li className={`field-distribution-value ${expanded ? "is-expanded" : ""}`}>
    <button type="button" className="field-value-pivot" disabled={!enabled} onClick={() => onFilter?.(field, value)} title={`Filter ${field}: ${value}`}>
      <span className="field-value-bar" style={{ width: `${present ? count / present * 100 : 0}%` }} />
      {expanded ? <span>{enabled ? "Filter this value" : "Filtering unavailable"}</span> : <code ref={content} id={id} className="field-value-text"><LogText value={value} /></code>}<span>{present ? Math.round(count / present * 100) : 0}%</span>
    </button>
    {expanded && <code id={id} tabIndex={0} role="region" aria-label={`Full ${field} value · scroll to read`} className="field-value-text"><LogText value={value} /></code>}
    {(clipped || expanded) && <button type="button" className="field-value-expand" aria-expanded={expanded} aria-controls={id} onClick={() => setExpanded(!expanded)}>{expanded ? "− collapse" : "+ expand"}</button>}
  </li>;
}

export function LogFieldBrowser({ events, columns, onColumns, onFilter }: { events: LogEvent[]; columns: string[]; onColumns: (columns: string[]) => void; onFilter?: (field: string, value: string) => void }) {
  const [search, setSearch] = useState(""), [focused, setFocused] = useState("message");
  const fields = Array.from(new Set([...observedLogFields(events), ...columns]));
  const stats = pageFieldStats(events, focused);
  return <aside className="log-field-browser" aria-label="Log fields"><header><h2>Fields</h2><span>{fields.length}</span></header><label>Search field names<input type="search" value={search} maxLength={256} onChange={(e) => setSearch(e.target.value)} /></label><div className="log-field-list">{fields.filter((field) => field.toLowerCase().includes(search.toLowerCase())).map((field) => <div key={field}><input type="checkbox" aria-label={`Column ${field}`} checked={columns.includes(field)} disabled={!columns.includes(field) && columns.length >= 10 || columns.includes(field) && columns.length === 1} onChange={() => onColumns(columns.includes(field) ? columns.filter((item) => item !== field) : [...columns, field])} /><span className="field-type" title={logFieldKind(events,field).label}>{logFieldKind(events,field).icon}</span><button type="button" aria-pressed={focused === field} onClick={() => setFocused(field)} onMouseEnter={() => setFocused(field)} onFocus={() => setFocused(field)} title={field}>{field}</button></div>)}</div><button type="button" className="button subtle" onClick={() => onColumns(defaultLogColumns)}>Reset columns</button><details open className="log-field-stats"><summary>Value distribution</summary><strong>{focused}</strong><p>{stats.present} of {events.length} page events contain a value.</p><ol className="table-scroll field-value-list" tabIndex={0} aria-label="Field value distribution · scroll to read values">{stats.values.map(([value,count]) => <FieldDistributionValue key={`${focused}:${value}`} value={value} count={count} present={stats.present} field={focused} enabled={!!onFilter && !!pivotField(focused) && value.length <= 1024 && logFieldKind(events,focused).label !== "Structured value"} onFilter={onFilter} />)}</ol><p className="measurement-copy">Returned page only · choose a value to filter. Up to 10 columns.</p></details></aside>;
}

type AnalyticsQuery = { q: string; from: string; to: string; as_of: string; case_sensitive: boolean; bucket_seconds: number };
export function explorerAnalyticsMatches(value: LogAnalytics & { query?: AnalyticsQuery }, params: URLSearchParams) {
  const q = value.query;
  if (!q || !value.complete || q.q !== params.get("q") || Date.parse(q.from) !== Date.parse(params.get("from") || "") || Date.parse(q.to) !== Date.parse(params.get("to") || "") || Date.parse(q.as_of) !== Date.parse(params.get("as_of") || "") || Date.parse(value.as_of) !== Date.parse(q.as_of) || q.case_sensitive !== (params.get("case_sensitive") === "true") || !Number.isInteger(q.bucket_seconds) || q.bucket_seconds < 60 || q.bucket_seconds > 86400 || !Array.isArray(value.timeline) || !Number.isSafeInteger(value.total_events) || value.total_events < 0) return false;
  const step=q.bucket_seconds*1000, start=Math.floor(Date.parse(q.from)/step)*step, end=Date.parse(q.to), clocks=new Set<number>();
  let total=0;
  for(const bucket of value.timeline){const at=Date.parse(bucket.timestamp);if(!Number.isFinite(at)||at<start||at>=end||at%step!==0||clocks.has(at)||!Number.isSafeInteger(bucket.count)||bucket.count<0)return false;clocks.add(at);total+=bucket.count;}
  if (value.severity_timeline) {
    const totals = new Map<number, number>(), seen = new Set<string>();
    for (const row of value.severity_timeline) {
      const at = Date.parse(row.timestamp), key = `${at}:${row.severity}`;
      if (!clocks.has(at) || seen.has(key) || !["emergency", "alert", "critical", "error", "warning", "notice", "info", "debug", "unknown"].includes(row.severity) || !Number.isSafeInteger(row.count) || row.count < 0) return false;
      seen.add(key); totals.set(at, (totals.get(at) || 0) + row.count);
    }
    for (const row of value.timeline) if ((totals.get(Date.parse(row.timestamp)) || 0) !== row.count) return false;
  }
  return total===value.total_events;
}
export function logHistogramBins(timeline: LogAnalytics["timeline"], from: string, to: string, seconds: number) {
  const step = seconds*1000, start = Math.floor(Date.parse(from)/step)*step, end = Date.parse(to);
  if (!Number.isFinite(start) || !Number.isFinite(end) || step < 60000 || Math.ceil((end-start)/step) > 482) return [];
  const counts = new Map(timeline.map((row) => [Date.parse(row.timestamp), row.count]));
  return Array.from({length: Math.ceil((end-start)/step)}, (_, i) => ({start: Math.max(start+i*step, Date.parse(from)), end: Math.min(start+(i+1)*step,end), count: counts.get(start+i*step) || 0}));
}
export type DetectionMarker = { at: string; name: string; id: string };
export function ExplorerHistogram({ analytics, markers = [], onInterval }: { markers?: DetectionMarker[]; analytics: LogAnalytics & {query: AnalyticsQuery}; onInterval: (from: string, to: string) => void }) {
  const id = useId(), drag = useRef<number | null>(null), [selection, setSelection] = useState<[number,number] | null>(null);
  const bins = logHistogramBins(analytics.timeline, analytics.query.from, analytics.query.to, analytics.query.bucket_seconds);
  const peak = Math.max(1,...bins.map((bin) => bin.count));
  const severity = new Map<number, Record<string, number>>();
  for (const row of analytics.severity_timeline || []) {
    const at = Date.parse(row.timestamp), value = severity.get(at) || {};
    value[row.severity] = (value[row.severity] || 0) + row.count; severity.set(at, value);
  }
  const levels = ["emergency", "alert", "critical", "error", "warning", "notice", "info", "debug", "unknown"];
  const step = analytics.query.bucket_seconds * 1000;
  const stacked = !!analytics.severity_timeline;
  const visibleMarkers = markers.filter(m => Date.parse(m.at) >= Date.parse(analytics.query.from) && Date.parse(m.at) < Date.parse(analytics.query.to));
  function apply(a: number, b: number) { const low=Math.min(a,b), high=Math.max(a,b); if (bins[low] && bins[high]) onInterval(new Date(bins[low].start).toISOString(),new Date(bins[high].end).toISOString()); }
  function index(event: React.PointerEvent<SVGSVGElement>) { const bounds=event.currentTarget.getBoundingClientRect(); return Math.min(bins.length-1,Math.max(0,Math.floor((event.clientX-bounds.left)/bounds.width*bins.length))); }
  return <section className="log-query-histogram"><header><h2>Matching event volume</h2><span>{analytics.total_events.toLocaleString()} events · {analytics.query.bucket_seconds}s buckets</span></header><svg viewBox="0 0 720 112" preserveAspectRatio="none" role="img" aria-labelledby={id} onPointerDown={(e) => {if (!bins.length) return; drag.current=index(e);setSelection([drag.current,drag.current]);e.currentTarget.setPointerCapture(e.pointerId);}} onPointerMove={(e) => {if (drag.current !== null) setSelection([drag.current,index(e)]);}} onPointerUp={(e) => {if (drag.current !== null) apply(drag.current,index(e));drag.current=null;setSelection(null);}} onPointerCancel={() => {drag.current=null;setSelection(null);}}><title id={id}>Query-bound event volume. Click or drag to narrow time; equivalent interval buttons are below.</title>{[27, 54, 81].map(y => <line key={y} className="histogram-grid" x1={0} x2={720} y1={y} y2={y} />)}<line className="histogram-baseline" x1={0} x2={720} y1={108} y2={108} /><line className="histogram-baseline" x1={0} x2={0} y1={0} y2={108} />{bins.map((bin,i) => {
    const counts = severity.get(Math.floor(bin.start / step) * step) || {};
    let offset = 0;
    return <g key={bin.start}>{stacked ? levels.filter(level => counts[level]).map(level => { const count = counts[level], height = count / peak * 100; offset += height; return <rect key={level} className={`histogram-bar hist-sev-${level}`} x={i*720/bins.length} y={108-offset} width={Math.max(.5,720/bins.length-1)} height={height}><title>{dateLabel(new Date(bin.start).toISOString(),true)}: {count} {level} events</title></rect>; }) : <rect x={i*720/bins.length} y={108-bin.count/peak*100} width={Math.max(.5,720/bins.length-1)} height={bin.count/peak*100}><title>{dateLabel(new Date(bin.start).toISOString(),true)}: {bin.count}</title></rect>}</g>;
  })}{visibleMarkers.map(marker => { const x = (Date.parse(marker.at) - Date.parse(analytics.query.from)) / (Date.parse(analytics.query.to) - Date.parse(analytics.query.from)) * 720; return <line key={marker.id} className="histogram-detection" x1={x} x2={x} y1={0} y2={112}><title>Detection: {marker.name} · {dateLabel(marker.at,true)}</title></line>; })}{selection && <rect className="histogram-selection" x={Math.min(...selection)*720/bins.length} y={0} width={(Math.abs(selection[1]-selection[0])+1)*720/bins.length} height={112} />}</svg><div className="histogram-legend">{stacked ? ([["Critical","critical"],["Error","error"],["Warning","warning"],["Info / notice","info"],["Debug / unknown","unknown"]] as const).map(([name,level]) => <span key={name} className={`hist-sev-${level}`}><i aria-hidden="true" />{name}</span>) : <span>Severity breakdown unavailable for this snapshot</span>}{visibleMarkers.length > 0 && <span>{visibleMarkers.length} detection markers referencing this results page</span>}</div><p className="measurement-copy"><bdi className="technical-value" dir="ltr">{dateLabel(analytics.query.from,true)}</bdi> → <bdi className="technical-value" dir="ltr">{dateLabel(analytics.query.to,true)}</bdi> · Click or drag to narrow.</p><details><summary>Select interval or read volume as a table</summary><div className="histogram-table"><table><thead><tr><th>Start</th><th>End</th><th className="numeric-value">Events</th><th>Investigate</th></tr></thead><tbody>{bins.map((bin,i) => <tr key={bin.start}><td><bdi className="technical-value" dir="ltr">{dateLabel(new Date(bin.start).toISOString(),true)}</bdi></td><td><bdi className="technical-value" dir="ltr">{dateLabel(new Date(bin.end).toISOString(),true)}</bdi></td><td className="numeric-value">{bin.count}</td><td><button type="button" className="button subtle" onClick={() => apply(i,i)}>Use interval</button></td></tr>)}</tbody></table></div></details></section>;
}
