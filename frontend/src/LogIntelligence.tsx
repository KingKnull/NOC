import { createPortal } from "react-dom";
import { LogQueryBar } from "./LogQueryBar";
import { LogEventFields, LogEventRelations } from "./LogEventFields";
import { CopyField } from "./CopyField";
import { clampLogColumnWidth, logColumnWidth, readLogTablePreferences, saveLogTablePreferences } from "./logTablePreferences";
import { carryIntent, intentBounds, rememberIntent, type WindowIntent } from "./evidenceWindow";
import { LogContextEvents, LogPatterns, pivotField, sessionQuery, surroundingQuery, useLogTail } from "./LogOperatorViews";
import { LogText, ExplorerHistogram, LogFieldBrowser, LogFieldAvailability, defaultLogColumns, logFieldValue, logCell, logSeverityExplanation, explorerAnalyticsMatches } from "./LogExplorerTools";
import { NetworkInvestigation, type NetworkProfile } from "./NetworkInvestigation";
import { AnomalyEvidence, AnomalyOverviewPanel, AnomalyQueue, BaselineManager, DetectorConfig, InvestigationList, TemplateTable, anomalyResponseValid, detectorUpdateBody, type AnomalyOverview, type LogAnomaly, type LogBaseline, type LogDetector, type LogTemplate } from "./LogAnomalies";
// Re-exported so the console component tests exercise the same module instance
// as the rest of the Log Intelligence views (a second bundle would duplicate React).
export { AnomalyEvidence, AnomalyOverviewPanel, AnomalyQueue, BaselineManager, DetectorConfig, InvestigationList, TemplateTable, anomalyResponseValid, detectorUpdateBody } from "./LogAnomalies";
import { NetworkProfileFields, emptyNetworkProfile } from "./NetworkProfileForm";
import { useEffect, useId, useRef, useState, type FormEvent, type ReactNode } from "react";
import { APIError, copyText, dateLabel, generateId, parseAPIResponse, request, type Entity, type Membership, type User } from "./api";
import { formatBytes } from "./operationalFormatting";
import { Icon } from "./icons";

export type LogEvent = {
  event_id: string; timestamp: string; received_timestamp: string; hostname: string; source_id: string;
  source_name: string; source_ip: string; destination_ip?: string; severity: string; message: string;
  application: string; process_id?: string; process_name?: string; service?: string; site: string; asset_id?: string; parser_name: string;
  parser_version: string; parse_status: string; event_category: string; event_action: string;
  event_outcome: string; user_name?: string; raw_sha256: string; structured_fields: Record<string, unknown>;
  ingestion_metadata: Record<string, unknown>;
};
type LogRecord = { id: string; version: number; name?: string; state: string; site: string; created_by?: string; owner_id?: string; definition?: Record<string, unknown>; [key: string]: unknown };
type LogPage = { items: LogRecord[]; next_cursor?: string };
type SearchResult = { events: LogEvent[]; count: number; count_exact: boolean; complete: boolean; next_cursor?: string; as_of: string; duration_ms: number };
type Bucket = { value: string; count: number };
export type LogAnalytics = {
  total_events: number; events_per_second: number; critical_events: number; warning_events: number;
  sources: Bucket[]; hosts: Bucket[]; severities: Bucket[]; categories: Bucket[]; applications: Bucket[];
  severity_timeline?: { timestamp: string; severity: string; count: number }[];
  timeline: { timestamp: string; count: number }[]; complete: boolean; as_of: string;
  query?: { q: string; from: string; to: string; as_of: string; case_sensitive: boolean; bucket_seconds: number };
  source_status?: { active_sources: number; ingestion_failures: number; parsing_failures: number; complete: boolean };
};
type Health = { storage: { available: boolean; backend: string; detail?: string }; journal?: { bytes: number; max_bytes: number; events: number; max_events: number }; process_failures?: number; ingestion: string; search_indexing: string };
type Evaluation = { detections: { id: string; rule_name: string; match_count: number; source_event_ids: string[] }[]; coverage: { state: string; required: string[]; missing: string[]; explanation: string }; examined: number; eligible: number; ignored_late: number; ignored_skewed: number; complete: boolean };
type Investigation = { incident_id: string; events: LogEvent[]; items: { at: string; kind: string; action: string; resource_id: string; event_ids?: string[] }[]; complete: boolean; from: string; to: string };
type Tab = "dashboard" | "explorer" | "sources" | "rules" | "saved" | "investigation" | "anomalies" | "baselines" | "detectors";
const tabs: { id: Tab; label: string }[] = [{ id: "dashboard", label: "Dashboard" }, { id: "explorer", label: "Log explorer" }, { id: "anomalies", label: "Anomalies" }, { id: "sources", label: "Sources" }, { id: "rules", label: "Detection rules" }, { id: "detectors", label: "Anomaly detectors" }, { id: "baselines", label: "Baselines" }, { id: "saved", label: "Saved searches" }, { id: "investigation", label: "Investigation" }];
const text = (value: unknown) => value === null || value === undefined ? "" : String(value);
const number = (value: unknown) => typeof value === "number" && Number.isFinite(value) ? value.toLocaleString(undefined, { maximumFractionDigits: value > 0 && value < 0.01 ? 6 : 2 }) : "Unavailable";
const pretty = (value: unknown) => JSON.stringify(value, null, 2);
const localTime = (date: Date) => new Date(date.getTime() - date.getTimezoneOffset() * 60_000).toISOString().slice(0, 16);

export function rollingLogSearch(parameters: string, hours: number, now = new Date()): string {
  if (!Number.isFinite(hours) || hours <= 0 || hours > 31 * 24) throw new Error("Invalid live search interval.");
  const params = new URLSearchParams(parameters);
  params.delete("cursor"); params.delete("as_of");
  params.set("from", new Date(now.getTime() - hours * 3_600_000).toISOString());
  params.set("to", now.toISOString());
  return params.toString();
}

export function buildLogQuery(query: string, filters: Record<string, string>): string {
  const allowed = new Set(["hostname", "source_id", "severity", "event.category", "application", "user_name", "source_ip"]);
  const pieces = Object.entries(filters).filter(([key, value]) => (allowed.has(key) || pivotField(key)) && value.trim()).map(([key, value]) => `${pivotField(key) || key}:${JSON.stringify(value.trim())}`);
  if (!pieces.length) return query.trim();
  return [query.trim() ? `(${query.trim()})` : "", ...pieces].filter(Boolean).join(" AND ");
}
export function logSearchSummary(result: SearchResult): string {
  const completeness = result.complete ? "query complete" : result.next_cursor ? "more matching events; next page available" : "incomplete result";
  return `${number(result.count)} ${result.count_exact ? "matching events" : "events returned; total not measured"} · ${number(result.duration_ms)} ms · ${completeness}`;
}
export function logPageSummary(result: Pick<SearchResult, "events" | "count" | "count_exact">, parameters: string, page: number): string {
  const params = new URLSearchParams(parameters);
  const order = params.get("ascending") === "true" ? "Oldest first" : "Newest first";
  const total = result.count_exact ? `${number(result.count)} matching events in the selected window` : "total matching events not measured";
  return `Page ${page} · ${number(result.events.length)} ${result.events.length === 1 ? "event" : "events"} shown · ${total} · ${order} · up to ${params.get("limit") || "100"} events per page`;
}
export function logResultPageLabel(result: Pick<SearchResult, "count" | "count_exact">, parameters: string, page: number): string {
  const limit = Number(new URLSearchParams(parameters).get("limit") || "100");
  const pages = result.count_exact && Number.isSafeInteger(limit) && limit > 0 ? Math.max(1, Math.ceil(result.count / limit)) : null;
  return `Page ${number(page)}${pages === null ? " · total unknown" : ` of ${number(pages)}`}`;
}
// NOC-10: the interval that was actually evaluated, shown as concrete UTC
// instants beside the result. The query's form values are intent; these are the
// bounds the server was asked for, so a relative range cannot be mistaken for
// an exact one and two visits are comparable.
export function logAppliedBounds(parameters: string): string {
  const params = new URLSearchParams(parameters);
  const from = params.get("from"), to = params.get("to");
  if (!from || !to) return "Applied UTC bounds not recorded";
  return `Applied UTC ${dateLabel(from, true)} to ${dateLabel(to, true)}`;
}
export function logResultSummary(result: SearchResult, parameters: string, page: number): string {
  return `${number(result.count)} ${result.count_exact ? "events" : "events returned · total not measured"} · ${number(result.duration_ms)} ms · ${logResultPageLabel(result, parameters, page)}${!result.complete && !result.next_cursor ? " · incomplete result" : ""}`;
}

export function logOriginalBytes(value: { raw_base64: string }): Uint8Array {
  return Uint8Array.from(atob(value.raw_base64), (character) => character.charCodeAt(0));
}

export function logResponseValid(path: string, data: unknown): boolean {
  if (!data || typeof data !== "object" || Array.isArray(data)) return false;
  const row = data as Record<string, unknown>;
  const list = (value: unknown): value is unknown[] => Array.isArray(value);
  const event = (value: unknown) => !!value && typeof value === "object" && typeof (value as LogEvent).event_id === "string" && typeof (value as LogEvent).message === "string" && !!(value as LogEvent).structured_fields && typeof (value as LogEvent).structured_fields === "object";
  if (path.includes("/logs/analytics/")) return list(row.timeline) && row.timeline.every((item) => !!item && typeof item === "object" && typeof (item as {count:number}).count === "number") && list(row.sources) && list(row.hosts) && list(row.severities) && typeof row.total_events === "number" && typeof row.complete === "boolean";
  if (path.endsWith("/logs/health")) return !!row.storage && typeof row.storage === "object" && typeof (row.storage as Health["storage"]).available === "boolean" && typeof row.search_indexing === "string";
  if (path.includes("/logs/search?")) return list(row.events) && row.events.every(event) && typeof row.count === "number" && typeof row.complete === "boolean" && typeof row.as_of === "string";
  if (path.includes("/logs/events/")) return event(data);
  if (path.includes("/logs/anomal")) return anomalyResponseValid(path, data);
  if (path.endsWith("/logs/baselines") || path.endsWith("/logs/detectors") || path.endsWith("/logs/templates")) return anomalyResponseValid(path, data);
  if (path.includes("/logs/investigations/")) return list(row.events) && row.events.every(event) && list(row.items) && typeof row.complete === "boolean";
  if (path.includes("/logs/")) return list(row.items) && row.items.every((item) => !!item && typeof item === "object");
  return true;
}

function useLogResource<T>(path: string | null, refresh: number, viewKey = path) {
  const key = `${viewKey}`;
  const requestKey = `${path}:${refresh}`;
  const [state, setState] = useState<{ key: string; requestKey?: string; data?: T; error?: string; loading?: boolean }>({ key: "" });
  useEffect(() => {
    if (!path) return;
    const abort = new AbortController();
    // Preserve the same authorized view during background updates. A changed
    // manual query/authority has a different view key and clears old evidence.
    setState(previous => ({ key, requestKey, loading: true, data: previous.key === key ? previous.data : undefined }));
    request<T>(path, { signal: abort.signal }).then((data) => {
      if (!abort.signal.aborted) setState(logResponseValid(path, data) ? { key, requestKey, data } : { key, requestKey, error: "The log API returned malformed evidence. Refresh or check storage health." });
    }).catch((error: Error) => {
      if (!abort.signal.aborted) setState({ key, requestKey, error: error.message });
    });
    return () => abort.abort();
  }, [path, key, requestKey]);
  return state.key === key ? { ...state, loading: state.loading || state.requestKey !== requestKey } : { key, loading: !!path };
}

function LoadState({ error, children }: { error?: string; children?: ReactNode }) {
  return error ? <p className="error-banner" role="alert">{error}</p> : <p className="log-empty" role="status">{children || "Reading authorized log records…"}</p>;
}
function Status({ value }: { value: string }) { return <span className={`log-status ${["emergency", "alert", "critical", "error", "failed"].includes(value) ? "log-critical" : value === "warning" ? "log-warning" : ""}`}>{value || "unknown"}</span>; }
function LogMetrics({ values }: { values: [string, unknown][] }) { return <dl className="log-metrics">{values.map(([label, value]) => <div key={label}><dt>{label}</dt><dd>{number(value)}</dd></div>)}</dl>; }

export function LogVolumeChart({ timeline, onInterval, bucketSeconds = 60 }: { timeline: LogAnalytics["timeline"]; onInterval?: (from: string, to: string) => void; bucketSeconds?: number }) {
  const id = useId();
  if (!timeline?.length) return <LoadState>No stored events in this interval.</LoadState>;
  const maximum = Math.max(...timeline.map((bucket) => bucket.count), 0);
  const scale = Math.max(maximum, 1);
  return <figure className="log-volume"><svg role="img" aria-labelledby={id} viewBox="0 0 720 160" preserveAspectRatio="none"><title id={id}>{`Stored event volume: ${timeline.reduce((sum, bucket) => sum + bucket.count, 0)} events across ${timeline.length} intervals`}</title><line x1="0" y1="150" x2="720" y2="150" />{timeline.map((bucket, i) => <rect key={bucket.timestamp} x={(i + 0.5) * 720 / timeline.length - Math.min(24, Math.max(1, 720 / timeline.length - 2)) / 2} y={150 - bucket.count / scale * 140} width={Math.min(24, Math.max(1, 720 / timeline.length - 2))} height={bucket.count / scale * 140}><title>{`${dateLabel(bucket.timestamp, true)}: ${bucket.count} events`}</title></rect>)}</svg><figcaption><span><bdi className="technical-value" dir="ltr">{dateLabel(timeline[0].timestamp, true)}</bdi></span><span>Peak {number(maximum)} events / interval</span><span><bdi className="technical-value" dir="ltr">{dateLabel(timeline[timeline.length - 1].timestamp, true)}</bdi></span></figcaption><details><summary>Read event volume as a table</summary><table><thead><tr><th>Interval</th><th className="numeric-value">Events</th>{onInterval && <th>Investigate</th>}</tr></thead><tbody>{timeline.map((bucket) => <tr key={bucket.timestamp}><td><bdi className="technical-value" dir="ltr">{dateLabel(bucket.timestamp, true)}</bdi></td><td className="numeric-value">{number(bucket.count)}</td>{onInterval && <td><button type="button" className="button subtle" onClick={() => onInterval(bucket.timestamp, new Date(Date.parse(bucket.timestamp) + bucketSeconds * 1000).toISOString())}>Explore interval</button></td>}</tr>)}</tbody></table></details></figure>;
}
function BucketList({ title, values, onValue }: { title: string; values?: Bucket[]; onValue?: (value: string) => void }) { return <section className="log-breakdown"><h3>{title}</h3>{!values?.length ? <p className="log-empty">No events in this interval.</p> : <ol>{values.slice(0, 10).map((bucket) => <li key={bucket.value}><span>{onValue && bucket.value ? <button type="button" className="log-message-button" onClick={() => onValue(bucket.value)}>{bucket.value}</button> : bucket.value || "Unknown"}</span><strong>{number(bucket.count)}</strong></li>)}</ol>}</section>; }

function ExplorerStart({ health, healthError, sources, sourcesError, saved, savedError, onSource, onSaved, onAll }: { health?: Health; healthError?: string; sources?: LogRecord[]; sourcesError?: string; saved?: LogRecord[]; savedError?: string; onSource: (id: string) => void; onSaved: (row: LogRecord) => void; onAll: () => void }) {
  const active = (sources || []).filter(row => row.state === "enabled").sort((a,b) => text(b.last_received_at).localeCompare(text(a.last_received_at))).slice(0,5);
  return <section className="log-start"><header><h3>Find your next signal</h3><button type="button" className="button secondary" onClick={onAll}>Clear filters and search all logs</button></header><div className="log-start-columns"><div><h4>Ingestion health</h4>{health ? <><Status value={health.storage.available ? "available" : "unavailable"} /><p>{health.storage.backend} · {health.search_indexing.replaceAll("_", " ")}</p>{health.journal && <p>{number(health.journal.events)} protected spool records</p>}</> : <p>{healthError || "Reading storage health…"}</p>}</div><div><h4>Recently active collectors</h4>{!sources ? <p>{sourcesError || "Reading authorized sources…"}</p> : !active.length ? <p>No enabled log sources in this scope. Configure a source in Sources.</p> : active.map(row => <button type="button" className="log-start-pivot" key={row.id} onClick={() => onSource(row.id)}><strong>{row.name || row.id}</strong><span>{row.last_received_at ? dateLabel(text(row.last_received_at),true) : "No received event reported"}</span></button>)}</div><div><h4>Saved query pivots</h4>{!saved ? <p>{savedError || "Reading saved queries…"}</p> : !saved.length ? <p>No saved queries yet. Save a useful search from the results toolbar.</p> : saved.filter(row => row.state !== "archived").slice(0,5).map(row => <button type="button" className="log-start-pivot" key={row.id} onClick={() => onSaved(row)}><strong>{row.name}</strong><code>{text(row.query) || "All events"}</code></button>)}</div></div></section>;
}

export function LogDashboard({ analytics, health, onExplore }: { analytics: LogAnalytics; health?: Health; onExplore?: (query: string, from?: string, to?: string) => void }) {
  return <><div className="log-measurement">Stored events · last hour · <bdi className="technical-value" dir="ltr">{dateLabel(analytics.as_of, true)}</bdi>{!analytics.complete && <strong>Incomplete analytics</strong>}</div><LogMetrics values={[["Total indexed events", analytics.total_events], ["Events / second", analytics.events_per_second], ["Errors", analytics.severities.find(row => row.value === "error")?.count ?? (analytics.complete ? 0 : undefined)], ["Critical events", analytics.critical_events], ["Warning events", analytics.warning_events], ["Enabled sources", analytics.source_status?.active_sources], ["Ingestion failures", analytics.source_status?.ingestion_failures], ["Parsing failures · lifetime", analytics.source_status?.parsing_failures], ["Protected spool bytes", health?.journal?.bytes]]} /><p className="measurement-copy">Source ingestion and parsing failure counters are cumulative. Failed parses remain searchable with <code>parse_status:failed</code>.</p><section className="log-card"><header><h2>Event volume</h2><span>{analytics.complete ? "Complete stored-event query" : "Incomplete query"}</span></header><LogVolumeChart timeline={analytics.timeline} bucketSeconds={analytics.query?.bucket_seconds} onInterval={onExplore ? (from, to) => onExplore("", from, to) : undefined} /></section><div className="log-breakdowns"><BucketList title="Top sources" values={analytics.sources} onValue={onExplore ? value => onExplore(`source_name:${JSON.stringify(value)}`) : undefined} /><BucketList title="Top hosts" values={analytics.hosts} onValue={onExplore ? value => onExplore(`hostname:${JSON.stringify(value)}`) : undefined} /><BucketList title="Severity distribution" values={analytics.severities} onValue={onExplore ? value => onExplore(`severity:${JSON.stringify(value)}`) : undefined} /><BucketList title="Top applications by volume" values={analytics.applications} onValue={onExplore ? value => onExplore(`application:${JSON.stringify(value)}`) : undefined} /><BucketList title="Event categories" values={analytics.categories} onValue={onExplore ? value => onExplore(`event_category:${JSON.stringify(value)}`) : undefined} /></div><section className="log-card"><header><h2>Collection and storage</h2>{health && <Status value={health.storage.available ? "available" : "unavailable"} />}</header>{health ? <><p>{health.storage.backend} · {health.search_indexing.replaceAll("_", " ")}</p>{health.journal ? <><label htmlFor="log-journal-capacity">Protected spool capacity: {formatBytes(health.journal.bytes)} / {formatBytes(health.journal.max_bytes)} ({number(health.journal.bytes)} / {number(health.journal.max_bytes)} bytes)</label><meter id="log-journal-capacity" min={0} max={health.journal.max_bytes} value={health.journal.bytes} /><p>{number(health.journal.events)} retained records / {number(health.journal.max_events)} configured limit</p></> : <p className="measurement-copy">Installation-wide protected spool usage requires whole-workspace administration access.</p>}</> : <p>Storage health is unavailable.</p>}</section></>;
}

type Props = { statusTargetId?: string; base: string; user: User; membership: Membership; siteSuggestions?: string[]; incidents?: Entity[]; assets?: Entity[]; initialTab?: Tab; initialQuery?: string; onQueryChanged?: (query: string) => void; onOpenIncident?: (id: string) => void; onOpenAsset?: (id: string) => void; onOpenAlert?: (id: string) => void;
  intent?: WindowIntent | null; onIntent?: (next: WindowIntent) => void; workspaceKey?: string };
// Log range values are hour counts. A carried 15m window has no hour equivalent,
// so it is reported as inexpressible rather than rounded up to an hour.
function logRangeHours(window: string): number | null {
  const hours = { "1h": 1, "6h": 6, "24h": 24 } as Record<string, number>;
  return hours[window] ?? null;
}

export function LogIntelligence({ statusTargetId, base, user, membership, siteSuggestions = [], incidents = [], assets = [], initialTab = "explorer", initialQuery = "", onQueryChanged, onOpenIncident, onOpenAsset, onOpenAlert, intent = null, onIntent, workspaceKey = "" }: Props) {
  const root = `${base}/logs`;
  const [tab, setTab] = useState<Tab>(initialTab);
  const [copiedSecret, setCopiedSecret] = useState(false);
  const [refresh, setRefresh] = useState(0);
  const [autoRefresh, setAutoRefresh] = useState(true);
  const [liveHours, setLiveHours] = useState<number | null>(null);
  const [visible, setVisible] = useState(document.visibilityState !== "hidden");
  useEffect(() => {
    const changed = () => setVisible(document.visibilityState !== "hidden");
    document.addEventListener("visibilitychange", changed);
    return () => document.removeEventListener("visibilitychange", changed);
  }, []);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const [query, setQuery] = useState(initialQuery);
  const [savedSearchID, setSavedSearchID] = useState("");
  const [filters, setFilters] = useState<Record<string, string>>({});
  // NOC-10: a window carried from another tool seeds this form only when the
  // log tool can express it. A relative window becomes hours; an absolute
  // interval fills the custom range. Nothing is applied without being shown.
  const carried = carryIntent(intent, "logs", Date.now());
  const seeded = carried.state === "applied" ? carried.intent : null;
  const [range, setRange] = useState(seeded?.kind === "relative" ? String(logRangeHours(seeded.window) ?? 24) : seeded?.kind === "absolute" ? "custom" : "24");
  const [from, setFrom] = useState(localTime(seeded?.kind === "absolute" ? new Date(seeded.from) : new Date(Date.now() - 24 * 3_600_000)));
  const [to, setTo] = useState(localTime(seeded?.kind === "absolute" ? new Date(seeded.to) : new Date()));
  const [caseSensitive, setCaseSensitive] = useState(false);
  const [ascending, setAscending] = useState(false);
  const [searchPath, setSearchPath] = useState<string | null>(null);
  const [searchParameters, setSearchParameters] = useState("");
  const [searchGeneration, setSearchGeneration] = useState(0);
  const [streaming, setStreaming] = useState(false);
  const [tailPaused, setTailPaused] = useState(false);
  const [pauseOnCritical, setPauseOnCritical] = useState(false);
  const [followNewest, setFollowNewest] = useState(true);
  const pauseCritical = useRef(() => setTailPaused(true)).current;
  const [frozenEvents, setFrozenEvents] = useState<LogEvent[] | null>(null);
  const [frozen, setFrozen] = useState(false);
  const [patterns, setPatterns] = useState(false);
  const [context, setContext] = useState<{ path: string; label: string } | null>(null);
  const [tablePreferences, setTablePreferences] = useState(readLogTablePreferences);
  const columns = tablePreferences.columns;
  function setColumns(columns: string[]) { setTablePreferences(previous => saveLogTablePreferences({ ...previous, columns })); }
  const [pageTrail, setPageTrail] = useState<string[]>([]);
  const [selected, setSelected] = useState<string[]>([]);
  const [eventID, setEventID] = useState("");
  const [originalState, setOriginal] = useState<{ event_id: string; raw_base64: string; raw_sha256: string } | null>(null);
  const original = originalState?.event_id === eventID ? originalState : null;
  const [originalError, setOriginalError] = useState("");
  const [historyPath, setHistoryPath] = useState<string | null>(null);
  const [sourceDraft, setSourceDraft] = useState<LogRecord | null>(null);
  const [ruleDraft, setRuleDraft] = useState<LogRecord | null>(null);
  const [savedDraft, setSavedDraft] = useState<LogRecord | null>(null);
  const [credential, setCredential] = useState<{ source: string; token: string } | null>(null);
  const [ruleJSON, setRuleJSON] = useState("");
  const [catalogueID, setCatalogueID] = useState("");
  const [ruleSite, setRuleSite] = useState(membership.sites?.[0] || "");
  const [testResult, setTestResult] = useState<Evaluation | null>(null);
  const [testFrom, setTestFrom] = useState(localTime(new Date(Date.now() - 3_600_000)));
  const [testTo, setTestTo] = useState(localTime(new Date()));
  const [reviewReason, setReviewReason] = useState("");
  const [incidentID, setIncidentID] = useState("");
  const [investigationID, setInvestigationID] = useState("");
  const actionAbort = useRef<AbortController | null>(null);
  if (!actionAbort.current) actionAbort.current = new AbortController();
  useEffect(() => { const abort = new AbortController(); actionAbort.current = abort; return () => abort.abort(); }, []);
  const mutation = useRef<{ content: string; key: string } | null>(null);
  const closeFocus = useRef<HTMLButtonElement | null>(null);
  const logRegion = useRef<HTMLElement | null>(null);
  const eventOrigin = useRef<HTMLElement | null>(null);
  const drawerWasOpen = useRef(false);
  function openEvent(id: string) {
    const active = document.activeElement;
    const drawer = closeFocus.current?.closest(".log-event-drawer");
    // A pivot inside the drawer keeps the original result control as its return
    // target; opening another result captures that new control before rendering.
    if (!drawer?.contains(active)) eventOrigin.current = active instanceof HTMLElement && active !== document.body ? active : null;
    setEventID(id);
  }
  const originalAbort = useRef<AbortController | null>(null);
  useEffect(() => { originalAbort.current?.abort(); setOriginal(null); setOriginalError(""); return () => originalAbort.current?.abort(); }, [eventID]);
  const canConfigure = membership.state === "active" && ["admin", "lead"].includes(membership.role);
  const canWrite = membership.state === "active" && ["admin", "lead", "engineer", "operator"].includes(membership.role);
  const canExport = ["admin", "lead", "engineer"].includes(membership.role);
  const canAudit = ["admin", "lead", "auditor"].includes(membership.role);
  const analytics = useLogResource<LogAnalytics>(`${root}/analytics/overview`, refresh);
  const health = useLogResource<Health>(`${root}/health`, refresh);
  const listSection = tab === "sources" ? "sources" : tab === "rules" ? "rules" : tab === "saved" ? "saved-searches" : "";
  const [metadataCursor, setMetadataCursor] = useState("");
  const [metadataTrail, setMetadataTrail] = useState<string[]>([]);
  const [recentCursor, setRecentCursor] = useState("");
  const [recentTrail, setRecentTrail] = useState<string[]>([]);
  useEffect(() => { setMetadataCursor(""); setMetadataTrail([]); setHistoryPath(null); }, [tab]);
  const records = useLogResource<LogPage>(listSection ? `${root}/${listSection}${metadataCursor ? `?cursor=${encodeURIComponent(metadataCursor)}` : ""}` : null, refresh);
  const sources = records;
  const recentSearches = useLogResource<LogPage>(tab === "saved" ? `${root}/search-history${recentCursor ? `?cursor=${encodeURIComponent(recentCursor)}` : ""}` : null, refresh);
  const catalogue = useLogResource<{ items: Record<string, unknown>[] }>(tab === "rules" ? `${root}/catalogue` : null, refresh);
  const results = useLogResource<SearchResult>(searchPath, frozen ? 0 : refresh, liveHours !== null ? `${root}:live-search:${searchGeneration}` : searchPath);
  const drawerOpen = tab === "explorer" && !!results.data && !!eventID;
  useEffect(() => {
    if (drawerOpen) {
      drawerWasOpen.current = true;
      closeFocus.current?.focus();
    } else if (drawerWasOpen.current) {
      drawerWasOpen.current = false;
      const available = (node: HTMLElement | null): node is HTMLElement => !!node?.isConnected && !node.matches(":disabled") && !node.closest("[inert], [aria-hidden='true']") && node.getClientRects().length > 0 && getComputedStyle(node).visibility !== "hidden";
      // Query/results changes can remove the original control. Prefer the
      // current scrolling region, then the visible query or active section tab.
      const candidates = [eventOrigin.current,
        logRegion.current?.querySelector<HTMLElement>(".log-table-scroll[tabindex='0']") || null,
        logRegion.current?.querySelector<HTMLElement>("textarea[aria-label='AETHER query']") || null,
        logRegion.current?.querySelector<HTMLElement>(".log-tabs button[aria-current='page']") || null];
      candidates.find(available)?.focus();
      eventOrigin.current = null;
    }
  }, [drawerOpen, eventID]);
  const tail = useLogTail(root, streaming && visible && tab === "explorer" && !frozen && !eventID && !selected.length && !pageTrail.length && membership.state === "active", searchParameters, { paused: tailPaused, pauseOnCritical, onCritical: pauseCritical });
  const displayedEvents = frozen && frozenEvents ? frozenEvents : streaming ? tail.data?.events || [] : results.data?.events || [];
  useEffect(() => {
    if (streaming && followNewest && !tailPaused) logRegion.current?.querySelector(".log-table-scroll")?.scrollTo({ top: 0 });
  }, [streaming, followNewest, tailPaused, tail.data?.as_of]);
  const activeSources = useLogResource<LogPage>(tab === "explorer" ? `${root}/sources` : null, refresh);
  const savedPivots = useLogResource<LogPage>(tab === "explorer" ? `${root}/saved-searches` : null, refresh);
  const detectionRecords = useLogResource<LogPage>(tab === "explorer" && !streaming ? `${root}/detections` : null, refresh);
  const detectionMarkers = (detectionRecords.data?.items || []).flatMap(row => {
    const d = row.detection as { timestamp?: string; rule_name?: string; source_event_ids?: string[] } | undefined;
    return d?.timestamp && Array.isArray(d.source_event_ids) && d.source_event_ids.some(id => displayedEvents.some(e => e.event_id === id)) && row.state === "detected" ? [{ at: d.timestamp, name: d.rule_name || "Detection rule", id: row.id }] : [];
  });
  const histogramParams = new URLSearchParams(searchParameters);
  histogramParams.delete("cursor"); histogramParams.delete("saved_search_id");
  if (results.data) histogramParams.set("as_of", results.data.as_of);
  const histogram = useLogResource<LogAnalytics & { query: { q: string; from: string; to: string; as_of: string; case_sensitive: boolean; bucket_seconds: number } }>(tab === "explorer" && results.data ? `${root}/analytics/overview?${histogramParams}` : null, refresh);
  function narrowInterval(start: string, end: string) {
    setSearchGeneration(value => value + 1);
    setLiveHours(null);
    const params = new URLSearchParams(searchParameters); params.delete("cursor"); params.set("from", start); params.set("to", end);
    if (results.data) params.set("as_of", results.data.as_of);
    setStreaming(false); setFrozen(false);
    setRange("custom"); setFrom(localTime(new Date(start))); setTo(localTime(new Date(end)));
    setSearchParameters(params.toString()); setSearchPath(`${root}/search?${params}`); setPageTrail([]); setSelected([]); setEventID("");
  }
  const eventDetail = useLogResource<LogEvent>(eventID ? `${root}/events/${encodeURIComponent(eventID)}` : null, refresh);
  const history = useLogResource<{ items: LogRecord[] }>(historyPath, refresh);
  const investigation = useLogResource<Investigation>(investigationID ? `${root}/investigations/${encodeURIComponent(investigationID)}` : null, refresh);
  const incident = useLogResource<Entity>(investigationID ? `${base}/incidents/${encodeURIComponent(investigationID)}` : null, refresh);
  const evidence = useLogResource<LogPage>(tab === "investigation" ? `${root}/evidence` : null, refresh);
  const anomalyPage = useLogResource<{ items: LogAnomaly[]; count: number }>(tab === "anomalies" ? `${root}/anomalies?limit=200` : null, refresh);
  const anomalyOverview = useLogResource<AnomalyOverview>(tab === "dashboard" || tab === "anomalies" || tab === "baselines" || tab === "detectors" ? `${root}/anomaly-overview` : null, refresh);
  const baselineRows = useLogResource<{ items: LogBaseline[]; count: number }>(tab === "baselines" ? `${root}/baselines` : null, refresh);
  const detectorRows = useLogResource<{ items: LogDetector[]; count: number }>(tab === "detectors" || tab === "anomalies" ? `${root}/detectors` : null, refresh);
  const templateRows = useLogResource<{ items: LogTemplate[]; count: number }>(tab === "detectors" ? `${root}/templates` : null, refresh);
  const anomalyInvestigations = useLogResource<{ items: { id: string; anomaly_id: string; state: string; owner_id: string; rationale?: string; created_at: string }[] }>(tab === "anomalies" ? `${root}/anomaly-investigations` : null, refresh);
  const [anomalyFocus, setAnomalyFocus] = useState("");
  const focusedAnomaly = anomalyPage.data?.items.find(item => item.id === anomalyFocus) || anomalyPage.data?.items[0];
  const canConfigureAnomaly = canConfigure;

  const liveEligible = autoRefresh && !streaming && !frozen && visible && membership.state === "active" && !busy && !eventID && !selected.length && !pageTrail.length &&
    (tab === "dashboard" || tab === "explorer" && liveHours !== null && range !== "custom");
  const liveSettled = tab === "dashboard" ? !analytics.loading && !health.loading && !!(analytics.data || analytics.error) && !!(health.data || health.error) :
    !results.loading && !histogram.loading && !!(results.data || results.error) && (!results.data || !!(histogram.data || histogram.error));
  useEffect(() => {
    if (!liveEligible || !liveSettled) return;
    const timer = setTimeout(() => {
      if (tab === "explorer" && liveHours !== null) {
        const params = rollingLogSearch(searchParameters, liveHours);
        setSearchParameters(params); setSearchPath(`${root}/search?${params}`);
      } else setRefresh((value) => value + 1);
    }, 10_000);
    return () => clearTimeout(timer);
  }, [liveEligible, liveSettled, tab, liveHours, root, searchParameters, refresh]);
  useEffect(() => { if (tab === "explorer" && !searchPath) runSearch(); }, [tab, searchPath]);

  async function mutate<T>(path: string, method: string, body?: unknown, version?: number): Promise<T | null> {
    if (busy || actionAbort.current?.signal.aborted) return null;
    setBusy(true); setError(""); setNotice("");
    const content = JSON.stringify([path, method, body, version]);
    if (mutation.current?.content !== content) mutation.current = { content, key: generateId() };
    try {
      const result = await request<T>(path, { method, body, version, csrf: user.csrf_token, idempotencyKey: mutation.current.key, signal: actionAbort.current?.signal });
      if (actionAbort.current?.signal.aborted) return null;
      mutation.current = null; setRefresh((value) => value + 1); setNotice("Change recorded."); return result;
    } catch (cause) {
      if (!actionAbort.current?.signal.aborted) setError((cause as Error).message);
      return null;
    } finally { if (!actionAbort.current?.signal.aborted) setBusy(false); }
  }
  async function anomalyFeedback(id: string, feedback: string) {
    const row = anomalyPage.data?.items.find(item => item.id === id);
    if (!row) { setError("Reload the current anomaly before recording feedback."); return; }
    await mutate(`${root}/anomalies/${encodeURIComponent(id)}/feedback`, "POST", { feedback }, row.version);
  }
  async function anomalyInvestigate(id: string, note: string) {
    const row = anomalyPage.data?.items.find(item => item.id === id);
    if (!row) { setError("Reload the current anomaly before opening an investigation."); return; }
    const result = await mutate<{ id: string }>(`${root}/anomalies/${encodeURIComponent(id)}/investigate`, "POST", note.trim() ? { note: note.trim() } : {}, row.version);
    if (result) setNotice(`Investigation ${result.id} opened from anomaly ${id}.`);
  }
  async function evaluateDetectors() {
    const first = detectorRows.data?.items[0]?.id;
    if (!first) {
      setError("No detector configuration exists yet: the detection worker seeds the built-in drafts as disabled drafts on its first cycle, and nothing can be evaluated until then.");
      return;
    }
    const result = await mutate<{ anomalies: number; events_examined: number; state: string; detail?: string }>(`${root}/detectors/${encodeURIComponent(first)}/evaluate`, "POST", {});
    if (result) setNotice(`Detector evaluation ${result.state.replaceAll("_", " ")}: ${result.anomalies} anomaly record(s) from ${result.events_examined} retained events.${result.detail ? ` ${result.detail}` : ""}`);
  }
  async function retrainBaseline(id: string) {
    const row = baselineRows.data?.items.find(item => item.id === id);
    if (!row) { setError("Reload the current baseline before retraining."); return; }
    await mutate(`${root}/baselines/${encodeURIComponent(id)}/retrain`, "POST", {}, row.version);
  }
  async function saveDetector(detector: LogDetector, patch: Record<string, unknown>) {
    // The update contract is a detector definition plus an optional state
    // field; nothing else in the stored record is client-editable.
    const definition = detectorUpdateBody(detector, patch);
    const state = typeof definition.state === "string" ? definition.state : undefined;
    delete definition.state;
    // The server requires the stored state and definition.enabled to agree, so
    // an enable/disable request sets both rather than relying on the stored flag.
    if (state) definition.enabled = state === "enabled";
    await mutate(`${root}/detectors/${encodeURIComponent(detector.id)}`, "PUT", state ? { ...definition, state } : definition, detector.version);
  }
  function runSearch(event?: FormEvent, appliedQuery = query, appliedFilters = filters, appliedSavedID = savedSearchID, appliedAscending = ascending) {
    setFrozen(false); setFrozenEvents(null); setContext(null);
    setSearchGeneration(value => value + 1);
    event?.preventDefault(); setError("");
    const until = range === "custom" ? new Date(to) : new Date();
    const since = range === "custom" ? new Date(from) : new Date(until.getTime() - Number(range) * 3_600_000);
    if (!Number.isFinite(since.getTime()) || !Number.isFinite(until.getTime()) || until <= since) { setError("Select a valid positive time interval."); return; }
    const params = new URLSearchParams({ q: buildLogQuery(appliedQuery, appliedFilters), from: since.toISOString(), to: until.toISOString(), limit: String(tablePreferences.pageSize), case_sensitive: String(caseSensitive), ascending: String(appliedAscending) });
    setTailPaused(false);
    setLiveHours(range === "custom" ? null : Number(range));
    // Remember exactly the interval that was evaluated, per authorized scope.
    // Remember exactly the bounds that were evaluated, whether they came from a
    // preset range or a custom interval. A preset is not remembered as its hour
    // count: the search may run up to 31 days, past the investigation window, and
    // rounding it back to a label would misdescribe the interval.
    onIntent?.({ kind: "absolute", from: since.toISOString(), to: until.toISOString() });
    if (appliedSavedID && params.get("q") === appliedQuery.trim()) params.set("saved_search_id", appliedSavedID);
    setSearchParameters(params.toString()); setSearchPath(`${root}/search?${params}`); setPageTrail([]); setSelected([]); setEventID(""); onQueryChanged?.(appliedQuery); setTab("explorer");
  }
  function pageSearch(cursor: string, previous = false) {
    setStreaming(false); setFrozen(false);
    setLiveHours(null);
    if (!results.data) return;
    const params = new URLSearchParams(searchParameters); params.set("as_of", results.data.as_of);
    if (cursor) params.set("cursor", cursor); else params.delete("cursor");
    setPageTrail(previous ? pageTrail.slice(0, -1) : [...pageTrail, new URLSearchParams(searchParameters).get("cursor") || ""]);
    setSearchParameters(params.toString()); setSearchPath(`${root}/search?${params}`); setSelected([]); setEventID("");
  }
  async function download(path: string, filename: string) {
    setError(""); setBusy(true);
    try {
      const response = await fetch(path, { credentials: "same-origin", signal: actionAbort.current?.signal });
      if (!response.ok) { await parseAPIResponse<never>(response, path); throw new APIError("Export unavailable.", response.status); }
      const blob = await response.blob(); if (actionAbort.current?.signal.aborted) return;
      saveBlob(blob, filename); setNotice("Authorized export downloaded.");
    } catch (cause) { if (!actionAbort.current?.signal.aborted) setError((cause as Error).message); }
    finally { if (!actionAbort.current?.signal.aborted) setBusy(false); }
  }
  async function loadOriginal() {
    originalAbort.current?.abort();
    const abort = new AbortController(); originalAbort.current = abort;
    setOriginal(null); setOriginalError("");
    try { const loaded = await request<{ raw_base64: string; raw_sha256: string }>(`${root}/events/${encodeURIComponent(eventID)}/original`, { signal: abort.signal }); if (!abort.signal.aborted && !actionAbort.current?.signal.aborted) setOriginal({ event_id: eventID, ...loaded }); }
    catch (cause) { if (!abort.signal.aborted && !actionAbort.current?.signal.aborted) setOriginalError((cause as Error).message); }
  }
  async function lifecycle(section: string, row: LogRecord, action: string) {
    if (!reviewReason.trim()) { setError("Record a review reason before changing configuration state."); return; }
    if (await mutate(`${root}/${section}/${row.id}/${action}`, "POST", { reason: reviewReason }, row.version)) setReviewReason("");
  }
  async function testRule(row: LogRecord) {
    setTestResult(null);
    const start = new Date(testFrom), end = new Date(testTo);
    if (!Number.isFinite(start.getTime()) || !Number.isFinite(end.getTime()) || end <= start || end.getTime() - start.getTime() > 86_400_000) { setError("Historical rule tests require a positive interval of at most 24 hours."); return; }
    const result = await mutate<Evaluation>(`${root}/rules/${row.id}/test`, "POST", { from: start.toISOString(), to: end.toISOString() }, row.version);
    if (result) setTestResult(result);
  }
  function openInvestigationEvent(id: string) {
    setLiveHours(null); setSearchGeneration(value => value + 1);
    const context = investigation.data;
    if (!context) return;
    const q = `event_id:${JSON.stringify(id)}`;
    const params = new URLSearchParams({ q, from: context.from, to: context.to, limit: "100", case_sensitive: "false", ascending: "false" });
    setSavedSearchID(""); setQuery(q); setFilters({}); setSearchParameters(params.toString()); setSearchPath(`${root}/search?${params}`);
    setPageTrail([]); setSelected([]); openEvent(id); setTab("explorer");
  }
  function applyRecentSearch(row: LogRecord) {
    setSearchGeneration(value => value + 1);
    setLiveHours(null);
    const start = new Date(text(row.from)), end = new Date(text(row.to));
    if (!Number.isFinite(start.getTime()) || !Number.isFinite(end.getTime()) || end<=start) { setError("The retained search interval is invalid."); return; }
    const query = text(row.query);
    const params = new URLSearchParams({ q: query, from: start.toISOString(), to: end.toISOString(), limit: "100", case_sensitive: "false", ascending: "false" });
    setSavedSearchID(""); setQuery(query); setFilters({}); setRange("custom"); setFrom(localTime(start)); setTo(localTime(end)); setCaseSensitive(false); setAscending(false);
    setSearchParameters(params.toString()); setSearchPath(`${root}/search?${params}`); setPageTrail([]); setSelected([]); setEventID(""); setTab("explorer"); onQueryChanged?.(query);
  }
  function applyFacet(name: string, value: string) {
    const key = pivotField(name); if (!key || value.length > 1024) return;
    const next = { ...filters, [name]: value }; setFilters(next); setSavedSearchID("");
    runSearch(undefined, query, next, "");
  }
  function openContext(e: LogEvent, session: boolean) {
    const around = surroundingQuery(e), q = session ? sessionQuery(e) : around?.q;
    if (!q || !around) return;
    const current = new URLSearchParams(searchParameters);
    const params = new URLSearchParams({ q, from: session ? current.get("from") || around.from : around.from, to: session ? current.get("to") || around.to : around.to, limit: "100", ascending: "true", case_sensitive: "true" });
    if (results.data) params.set("as_of", results.data.as_of);
    setContext({ path: `${root}/search?${params}`, label: session ? "Observed process / session links" : "Surrounding host events · ±5 seconds" });
  }
  function correlateEvent(q: string, label: string) {
    const params = new URLSearchParams(searchParameters);
    params.set("q", q); params.set("limit", "100"); params.set("ascending", "true");
    params.delete("cursor"); params.delete("saved_search_id");
    if (results.data) params.set("as_of", results.data.as_of);
    setContext({ path: `${root}/search?${params}`, label });
  }
  function filterEvent(term: string) {
    const applied = new URLSearchParams(searchParameters).get("q") || "";
    const next = applied ? `(${applied}) AND ${term}` : term;
    const params = new URLSearchParams(searchParameters); params.set("q", next);
    params.delete("cursor"); params.delete("saved_search_id");
    if (results.data) params.set("as_of", results.data.as_of);
    setQuery(next); setFilters({}); setSavedSearchID(""); setStreaming(false); setLiveHours(null);
    setSearchParameters(params.toString()); setSearchPath(`${root}/search?${params}`);
    setPageTrail([]); setSelected([]); setEventID(""); setContext(null); onQueryChanged?.(next);
  }
  function changeResultOrder(nextAscending: boolean) {
    if (!results.data || streaming) return;
    const params = new URLSearchParams(searchParameters);
    params.set("ascending", String(nextAscending)); params.set("as_of", results.data.as_of); params.delete("cursor");
    setAscending(nextAscending); setLiveHours(null); setSearchParameters(params.toString());
    setSearchPath(`${root}/search?${params}`); setPageTrail([]); setSelected([]); setEventID("");
  }
  function exploreOverview(q: string, start?: string, end?: string) {
    const measured = analytics.data?.query;
    if (!measured) { setError("The overview did not supply its measured time window. Refresh before drilling into events."); return; }
    const from = new Date(Math.max(Date.parse(start || measured.from), Date.parse(measured.from))).toISOString();
    const to = new Date(Math.min(Date.parse(end || measured.to), Date.parse(measured.to))).toISOString();
    const params = new URLSearchParams({ q, from, to, as_of: measured.as_of, limit: String(tablePreferences.pageSize), ascending: "false", case_sensitive: String(measured.case_sensitive) });
    setStreaming(false); setFrozen(false); setFrozenEvents(null); setLiveHours(null); setQuery(q); setFilters({}); setSavedSearchID("");
    setRange("custom"); setFrom(localTime(new Date(from))); setTo(localTime(new Date(to)));
    setCaseSensitive(measured.case_sensitive); setAscending(false); setPageTrail([]); setSelected([]); setEventID("");
    setSearchParameters(params.toString()); setSearchPath(`${root}/search?${params}`); setTab("explorer");
    onIntent?.({ kind: "absolute", from, to }); onQueryChanged?.(q);
  }
  const siteOptions = [...new Set([...(membership.sites || []), ...siteSuggestions])].filter(Boolean);
  const selectedEvent = eventDetail.data;
  const statusTarget = statusTargetId ? document.getElementById(statusTargetId) : null;
  const updateControls = <div className="log-update-controls">
    <label className="log-checkbox"><input type="checkbox" aria-label="Auto refresh · 10 seconds" checked={autoRefresh} disabled={streaming || frozen} onChange={e => setAutoRefresh(e.target.checked)} />Auto refresh · 10s</label>
    {tab === "explorer" && <label className="log-checkbox"><input type="checkbox" checked={streaming} disabled={range === "custom" || frozen || !searchPath || membership.state !== "active"} onChange={e => { setStreaming(e.target.checked); setSelected([]); if (e.target.checked) { setPatterns(false); setAscending(false); runSearch(undefined, query, filters, savedSearchID, false); } }} />Live stream</label>}
    <span className="log-runtime-status" role="status" title={`Indexed snapshot: ${dateLabel(tail.data?.as_of || (tab === "dashboard" ? analytics.data?.as_of : results.data?.as_of), true)}`}>
      {streaming ? tail.status : frozen ? "Frozen selection" : (tab === "dashboard" ? analytics.loading : results.loading) ? "Updating…" : liveEligible ? "" : "Updates paused"}
    </span>
  </div>;
  return <section ref={logRegion} className="log-intelligence" aria-label="Log Intelligence">
    {statusTarget && createPortal(updateControls, statusTarget)}
    <div className="log-subnavigation"><nav className="log-tabs" aria-label="Log Intelligence sections">{tabs.map(item => <button key={item.id} className={tab === item.id ? "active" : ""} aria-current={tab === item.id ? "page" : undefined} onClick={() => setTab(item.id)}>{item.label}{item.id === "investigation" && selected.length > 0 && <span>{selected.length}</span>}</button>)}</nav><div className="log-navigation-actions">{!statusTarget && updateControls}<button className="button subtle" onClick={() => { if (tab === "explorer" && liveHours !== null && !frozen) { const params = rollingLogSearch(searchParameters, liveHours); setSearchParameters(params); setSearchPath(`${root}/search?${params}`); } setRefresh(v => v + 1); }} disabled={busy || frozen || streaming}><Icon name="refresh" />Refresh</button></div></div>
    {error && <p className="error-banner" role="alert">{error}</p>}{notice && <p className="log-notice" role="status">{notice}</p>}
    {membership.state !== "active" && <p className="log-notice">Retained workspace evidence. Configuration and investigation mutations are paused.</p>}
    {tab === "dashboard" && (analytics.data ? <><LogDashboard analytics={analytics.data} health={health.data} onExplore={exploreOverview} />{health.error && <LoadState error={health.error} />}
      <section className="log-card"><header><h2>Anomaly detection</h2>{anomalyOverview.data && <span className={`log-status ${anomalyOverview.data.engine_state === "detecting" ? "" : "log-warning"}`}>{anomalyOverview.data.engine_state.replaceAll("_", " ")}</span>}</header>
        {!anomalyOverview.data ? <LoadState error={anomalyOverview.error} /> : <><LogMetrics values={[["Detected anomalies", anomalyOverview.data.total_anomalies], ["Critical anomalies", anomalyOverview.data.critical_anomalies], ["New templates tracked", anomalyOverview.data.templates_tracked], ["Baselines ready", anomalyOverview.data.baselines_by_state?.ready || 0], ["Baselines learning", (anomalyOverview.data.baselines_by_state?.learning || 0) + (anomalyOverview.data.baselines_by_state?.insufficient_data || 0)], ["Detectors enabled", anomalyOverview.data.detectors_enabled]]} /><p className="measurement-copy">{anomalyOverview.data.detection_method}</p><button className="button secondary" onClick={() => setTab("anomalies")}>Open anomaly queue</button></>}
      </section></> : <LoadState error={analytics.error} />)}
    {tab === "explorer" && <>
      <form className="log-query-workbench" onSubmit={runSearch}><LogQueryBar query={query} onQuery={value => { setQuery(value); setSavedSearchID(""); }} events={displayedEvents} filters={filters} onRemove={key => { const next = { ...filters }; delete next[key]; setFilters(next); setSavedSearchID(""); runSearch(undefined, query, next, ""); }} /><div className="log-query-actions"><label>Time range<select value={range} onChange={e => { setRange(e.target.value); if (e.target.value === "custom") setStreaming(false); }}><option value="1">Last hour</option><option value="6">Last 6 hours</option><option value="24">Last 24 hours</option><option value="168">Last 7 days</option><option value="744">Last 31 days</option><option value="custom">Custom interval</option></select></label><label>Order<select value={String(ascending)} disabled={streaming} onChange={e => setAscending(e.target.value === "true")}><option value="false">Newest first</option><option value="true">Oldest first</option></select></label><label>Events per page<select value={tablePreferences.pageSize} disabled={streaming} onChange={e => setTablePreferences(previous => saveLogTablePreferences({ ...previous, pageSize: Number(e.target.value) }))}><option value="50">50</option><option value="100">100</option><option value="200">200</option></select></label><label className="log-checkbox"><input type="checkbox" checked={caseSensitive} onChange={e => setCaseSensitive(e.target.checked)} />Case sensitive</label><button className="button primary" type="submit" disabled={busy}><Icon name="search" />Search</button>{canWrite && <button className="button secondary" type="button" disabled={busy || !displayedEvents.length} onClick={() => { const ids = selected.length ? selected : displayedEvents.map(e => e.event_id).slice(0, 100); setSelected(ids); setFrozenEvents(displayedEvents); setStreaming(false); setAutoRefresh(false); setFrozen(true); setTab("investigation"); setNotice(`Frozen ${ids.length} event references. Choose an incident and supply the acquisition reason to preserve exact originals and their server SHA-256 manifest.`); }}>Freeze and pin to investigation</button>}</div>{range === "custom" && <div className="log-field-grid"><label>From · local time<input type="datetime-local" value={from} onChange={e => setFrom(e.target.value)} required /></label><label>To · local time<input type="datetime-local" value={to} onChange={e => setTo(e.target.value)} required /></label></div>}<details className="log-query-help"><summary>Query syntax · Ctrl+Enter to run</summary><p>Use field:value, quoted phrases, AND, OR, NOT, and parentheses. Suggestions and field distributions use returned events. Click a field value to add a removable filter. Windows are limited to 31 days.</p></details></form>
      {streaming && <><div className="log-tail-controls" aria-label="Live tail controls"><button type="button" className="button secondary" onClick={() => setTailPaused(!tailPaused)}>{tailPaused ? "Resume live tail" : "Pause live tail"}</button><label className="log-checkbox"><input type="checkbox" checked={followNewest} onChange={e => setFollowNewest(e.target.checked)} />Follow newest</label><label className="log-checkbox"><input type="checkbox" checked={pauseOnCritical} onChange={e => setPauseOnCritical(e.target.checked)} />Pause on critical event</label><span role="status">{tail.rate === undefined ? "Observation rate pending" : `${number(tail.rate)} newly observed IDs / second`}</span></div>{tail.error && <LoadState error={tail.error} />}<p className="log-notice" role="status">Newest 100 matching indexed events · refresh every 2 seconds · {tail.data?.overflow ? "More events match than this stream can show. Run a stored query for the complete interval." : "A bounded live view; indexing delay and late arrivals may affect visibility."}{tail.data && !tail.data.complete && !tail.data.overflow && " Incomplete index response."}</p></>}
      {!searchPath ? <LoadState>Choose a query and time interval, then search stored logs.</LoadState> : !results.data ? <LoadState error={results.error} /> : <><div className="log-result-heading"><p className="measurement-copy">{logAppliedBounds(searchParameters)}</p><p role="status">{streaming ? "Live view · newest matching indexed events; use stored search for totals and pagination" : logResultSummary(results.data, searchParameters, pageTrail.length + 1)}</p><div className="log-actions">{canExport && ["csv", "json"].map((format) => <button className="button secondary" key={format} disabled={busy || streaming || !!frozenEvents || !results.data?.events.length} onClick={() => download(`${root}/export?${searchParameters}&format=${format}`, `aether-logs-page.${format}`)}>Export this page · {format.toUpperCase()}</button>)}{canWrite && <button className="button secondary" onClick={() => { setQuery(new URLSearchParams(searchParameters).get("q") || query); setFilters({}); setSavedDraft(null); setTab("saved"); }}>Save query</button>}</div></div>{!streaming && <><details className="log-result-scope"><summary>Search interval · {new URLSearchParams(searchParameters).get("ascending") === "true" ? "Oldest first" : "Newest first"} · {displayedEvents.length.toLocaleString()} shown</summary><p className="measurement-copy">Event-time window: <time>{new URLSearchParams(searchParameters).get("from")}</time> — <time>{new URLSearchParams(searchParameters).get("to")}</time> · UTC. Older stored events may be outside this window; select Last 31 days or a custom interval to search history.</p></details></>}<LogFieldAvailability events={displayedEvents} live={streaming} onFilter={applyFacet} />{histogram.data && explorerAnalyticsMatches(histogram.data, histogramParams) ? <><div className="log-analysis-mode"><label className="log-checkbox"><input type="checkbox" checked={patterns} disabled={streaming} onChange={e => setPatterns(e.target.checked)} />Patterns</label></div>{patterns ? <LogPatterns root={root} parameters={histogramParams.toString()} onOpen={id => { setContext(null); openEvent(id); }} /> : <ExplorerHistogram analytics={histogram.data} markers={detectionMarkers} onInterval={narrowInterval} />}</> : <LoadState error={histogram.error || (histogram.data ? "Histogram evidence does not match this complete query snapshot." : undefined)}>Reading query-bound histogram…</LoadState>}<div className="log-field-workspace"><LogFieldBrowser events={displayedEvents} columns={columns} onColumns={setColumns} onFilter={applyFacet} /><div className={`log-explorer-layout ${eventID ? "with-detail" : ""}`}><div className="log-table-container"><LogEventTable columns={columns} widths={tablePreferences.widths} onWidth={(field, width) => setTablePreferences(previous => saveLogTablePreferences({ ...previous, widths: { ...previous.widths, [field]: width } }))} ascending={new URLSearchParams(searchParameters).get("ascending") === "true"} onTimestampSort={streaming ? undefined : changeResultOrder} events={displayedEvents} onFilter={applyFacet} selected={selected} onSelect={id => { if (streaming) { setFrozenEvents(displayedEvents); setStreaming(false); setFrozen(true); } setSelected(selected.includes(id) ? selected.filter(value => value !== id) : [...selected, id].slice(0, 100)); }} onOpen={id => { setStreaming(false); setContext(null); openEvent(id); }} /><div className="log-pagination" aria-label="Log result pages"><button type="button" className="button secondary" disabled={streaming || results.loading || !pageTrail.length} onClick={() => pageSearch(pageTrail[pageTrail.length - 1], true)} aria-label="Previous page">Previous</button><span>{logResultPageLabel(results.data, searchParameters, pageTrail.length + 1)}</span><button type="button" className="button secondary" disabled={streaming || results.loading || !results.data.next_cursor} onClick={() => pageSearch(results.data!.next_cursor!)} aria-label="Next page">Next</button></div>{!displayedEvents.length && <ExplorerStart health={health.data} healthError={health.error} sources={activeSources.data?.items} sourcesError={activeSources.error} saved={savedPivots.data?.items} savedError={savedPivots.error} onSource={id => { const next = { source_id: id }; setFilters(next); runSearch(undefined, "", next, ""); setQuery(""); }} onSaved={row => { setQuery(text(row.query)); setFilters({}); setSavedSearchID(row.id); runSearch(undefined, text(row.query), {}, row.id); }} onAll={() => { setQuery(""); setFilters({}); runSearch(undefined, "", {}, ""); }} />}</div>{eventID && <aside className="log-event-drawer" aria-label="Log event details" onKeyDown={(event) => { if (event.key === "Escape") setEventID(""); }}><header><h2>Event detail</h2><button ref={closeFocus} className="icon-button" aria-label="Close event detail" onClick={() => setEventID("")}><Icon name="close" /></button></header>{!selectedEvent ? <LoadState error={eventDetail.error} /> : <><div className="log-pivot-actions"><button className="button secondary" disabled={!surroundingQuery(selectedEvent)} onClick={() => openContext(selectedEvent, false)}>View surrounding events · ±5s</button><button className="button secondary" disabled={!sessionQuery(selectedEvent)} onClick={() => openContext(selectedEvent, true)}>Track session / PID</button></div>{context && <LogContextEvents path={context.path} label={context.label} onOpen={openEvent} />}<Status value={selectedEvent.severity} /><p className="measurement-copy">{logSeverityExplanation(selectedEvent)}</p><pre className="log-event-message table-scroll" tabIndex={0} role="region" aria-label="Full log event message · scroll to read"><LogText value={selectedEvent.message} /></pre><dl className="log-event-facts">{[["Event ID", selectedEvent.event_id], ["Source", selectedEvent.source_name || selectedEvent.source_id], ["Host", selectedEvent.hostname], ["Event time", dateLabel(selectedEvent.timestamp, true)], ["Received", dateLabel(selectedEvent.received_timestamp, true)], ["Site", selectedEvent.site], ["Application", selectedEvent.application], ["Category / action", `${selectedEvent.event_category} / ${selectedEvent.event_action}`], ["Parser", `${selectedEvent.parser_name} v${selectedEvent.parser_version} · ${selectedEvent.parse_status}`]].map(([label, value]) => <div key={label}><dt>{label}</dt><dd>{["Event ID", "Host", "Event time", "Received", "Application", "Category / action", "Parser"].includes(label) || label === "Source" && !selectedEvent.source_name ? <bdi className="technical-value" dir="ltr">{value || "Unknown"}</bdi> : value || "Unknown"}</dd></div>)}</dl><LogEventFields event={selectedEvent} onQuery={filterEvent} onCorrelate={correlateEvent} onOpenAsset={onOpenAsset} /><LogEventRelations root={root} eventID={selectedEvent.event_id} onOpenAlert={onOpenAlert} onOpenIncident={onOpenIncident} /><details open><summary>Structured fields</summary><pre className="table-scroll" tabIndex={0} role="region" aria-label="Log event structured fields">{pretty(selectedEvent.structured_fields)}</pre></details><details><summary>Ingestion provenance</summary><pre className="table-scroll" tabIndex={0} role="region" aria-label="Log event ingestion provenance">{pretty(selectedEvent.ingestion_metadata)}</pre></details><section><h3>Original event</h3><p className="measurement-copy">Original bytes have separate access controls. Viewing them records an audit event.</p>{canAudit ? <button className="button secondary" disabled={busy} onClick={loadOriginal}>Load authorized original</button> : <p>Original-event access requires administration, lead or audit permission.</p>}{originalError && <LoadState error={originalError} />}{original && <><pre>{new TextDecoder().decode(logOriginalBytes(original))}</pre><p className="log-hash">SHA-256 {original.raw_sha256}</p><button className="button secondary" onClick={() => saveBlob(new Blob([logOriginalBytes(original) as BlobPart]), `aether-event-${eventID}.bin`)}>Download exact original bytes</button></>}</section></>}</aside>}</div></div>{selected.length > 0 && <div className="log-selection-bar"><strong>{selected.length} event references selected</strong><button className="button secondary" onClick={() => setTab("investigation")}>Link or preserve evidence</button><button className="button secondary" onClick={() => { setSelected([]); setFrozen(false); setFrozenEvents(null); }}>Clear selection</button></div>}</>}
    </>}
    {tab === "anomalies" && <>
      {anomalyOverview.data ? <AnomalyOverviewPanel overview={anomalyOverview.data} busy={busy || !detectorRows.data} canConfigure={canConfigureAnomaly} onEvaluate={evaluateDetectors} /> : <LoadState error={anomalyOverview.error} />}
      {!anomalyPage.data ? <LoadState error={anomalyPage.error} /> : <>
        <AnomalyQueue anomalies={anomalyPage.data.items} count={anomalyPage.data.count} canWrite={canWrite} canConfigure={canConfigureAnomaly} busy={busy} onFeedback={anomalyFeedback} onInvestigate={anomalyInvestigate} onEvaluate={evaluateDetectors} />
        <section className="log-card"><header><h2>Anomaly detail</h2>{anomalyPage.data.items.length > 1 && <label>Detection<select value={anomalyFocus} onChange={event => setAnomalyFocus(event.target.value)}>{anomalyPage.data.items.map(item => <option key={item.id} value={item.id}>{item.description} · {item.severity}</option>)}</select></label>}</header>
          {!focusedAnomaly ? <p className="log-empty">No anomaly selected.</p> : <><dl className="log-inline-facts"><div><dt>Baseline comparison</dt><dd>Expected {String(focusedAnomaly.expected_baseline ?? "not recorded")} · observed {String(focusedAnomaly.observed_value ?? "not recorded")} · deviation {String(focusedAnomaly.deviation_score ?? "not recorded")}</dd></div><div><dt>Detection method</dt><dd>{focusedAnomaly.detection_method}</dd></div><div><dt>Evidence quality</dt><dd>Confidence {String(focusedAnomaly.confidence ?? "not recorded")} · baseline {focusedAnomaly.baseline_state}</dd></div><div><dt>Affected host</dt><dd>{focusedAnomaly.hostname || focusedAnomaly.group_values?.hostname || "Workspace"}</dd></div></dl><p>{focusedAnomaly.explanation}</p>
            <AnomalyEvidence key={`${root}:${focusedAnomaly.id}:${focusedAnomaly.version}`} root={root} anomaly={focusedAnomaly} canWrite={canWrite} busy={busy} onFeedback={anomalyFeedback} onInvestigate={anomalyInvestigate} />
            <h3>Related investigations</h3>{!anomalyInvestigations.data ? <LoadState error={anomalyInvestigations.error} /> : <InvestigationList investigations={anomalyInvestigations.data.items.filter(item => item.anomaly_id === focusedAnomaly.id)} />}
          </>}
        </section>
      </>}
    </>}
    {tab === "baselines" && <>
      <div className="log-section-heading"><div><h2>Baseline management</h2><p>Baselines are persisted per detector group. Retraining discards the current statistics and re-learns from new complete windows.</p></div></div>
      {anomalyOverview.data && <dl className="log-metrics">{Object.entries(anomalyOverview.data.baselines_by_state || {}).map(([state, value]) => <div key={state}><dt>{state}</dt><dd>{number(value)}</dd></div>)}</dl>}
      {!baselineRows.data ? <LoadState error={baselineRows.error} /> : <BaselineManager baselines={baselineRows.data.items} canConfigure={canConfigureAnomaly} busy={busy} onRetrain={retrainBaseline} />}
    </>}
    {tab === "detectors" && <>
      <div className="log-section-heading"><div><h2>Anomaly detectors</h2><p>All detectors are deterministic statistics. There is no machine learning component; ADR-011 forbids it and this engine does not offer it.</p></div></div>
      {!detectorRows.data ? <LoadState error={detectorRows.error} /> : <DetectorConfig detectors={detectorRows.data.items} canConfigure={canConfigureAnomaly} busy={busy} onSave={saveDetector} />}
      <section className="log-card"><header><h3>Extracted templates</h3><span>Lifecycle records from detector evaluation</span></header>{!templateRows.data ? <LoadState error={templateRows.error} /> : <TemplateTable templates={templateRows.data.items} />}</section>
    </>}
    {tab === "sources" && <><div className="log-section-heading"><div><h2>Registered sources</h2><p>Source configuration is approved independently before ingestion.</p></div>{canConfigure && <button className="button secondary" onClick={() => setSourceDraft(null)}>New source</button>}</div>{credential && <section className="log-secret"><h3>Provision this collector credential</h3><p>Source {credential.source}. Copy the token into the collector&apos;s protected secret configuration. This view is temporary.</p><textarea aria-label="New collector credential" readOnly value={credential.token} /><div className="log-secret-actions"><button type="button" className="button primary" onClick={async () => { const ok = await copyText(credential.token); setCopiedSecret(ok); setNotice(ok ? "Collector credential copied to clipboard." : "Select the token text above to copy manually."); }}><Icon name="copy" />{copiedSecret ? "Copied" : "Copy token"}</button><button type="button" className="button secondary" onClick={() => { setCredential(null); setCopiedSecret(false); }}>Dismiss credential</button></div></section>}{!sources.data ? <LoadState error={sources.error} /> : <div className="log-record-list">{!sources.data.items.length && <LoadState>No sources registered. An authorized administrator or lead can create one.</LoadState>}{sources.data.items.map((row) => <article className="log-record" key={row.id}><header><h3>{row.name}</h3><Status value={row.state} /></header><p>{text(row.source_type)} · {row.site} · revision {row.version}</p><dl className="log-inline-facts"><div><dt>Last received event</dt><dd>{row.last_received_at ? dateLabel(text(row.last_received_at), true) : "Never received"}</dd></div><div><dt>Source ID</dt><dd><code>{row.id}</code></dd></div><div><dt>Collector version</dt><dd>{text(row.collector_version) || "Not reported"}</dd></div></dl><div className="log-actions"><button className="button secondary" onClick={() => setHistoryPath(`${root}/sources/${row.id}/history`)}>History</button>{canConfigure && row.state !== "archived" && <><button className="button secondary" disabled={row.state === "enabled" || busy} onClick={() => setSourceDraft(row)}>Edit configuration</button><button className="button secondary" disabled={busy || row.state !== "enabled" && row.created_by === user.id} onClick={() => lifecycle("sources", row, row.state === "enabled" ? "disable" : "enable")}>{row.state === "enabled" ? "Disable" : "Independently enable"}</button><button className="button secondary" disabled={busy} onClick={() => mutate(`${root}/sources/${row.id}`, "DELETE", undefined, row.version)}>Archive</button></>}</div>{["zeek", "suricata"].includes(text(row.source_type)) && row.state === "enabled" && <details><summary>Inspect network metadata and findings</summary><NetworkInvestigation base={base} authorityKey={JSON.stringify([user.id, membership])} id={row.id} version={row.version} kind="source" editable={canWrite} actorId={user.id} csrf={user.csrf_token} /></details>}{row.created_by === user.id && row.state !== "enabled" && <p className="measurement-copy">Another currently authorized administrator or lead must approve this source.</p>}</article>)}</div>}{canConfigure && <><ReviewReason value={reviewReason} onChange={setReviewReason} /><SourceForm key={sourceDraft?.id || "new-source"} draft={sourceDraft} sites={siteOptions} assets={assets} busy={busy} onSubmit={async (body) => { const result = await mutate<LogRecord>(`${root}/sources${sourceDraft ? `/${sourceDraft.id}` : ""}`, sourceDraft ? "PUT" : "POST", body, sourceDraft?.version); if (result) { setSourceDraft(null); if (result.credential_token) { setCopiedSecret(false); setCredential({ source: result.id, token: text(result.credential_token) }); } } }} /></>}</>}
    {tab === "rules" && <><div className="log-section-heading"><div><h2>Deterministic detection rules</h2><p>Historical testing has no incident or notification side effects. Activation needs independent approval.</p></div>{canConfigure && <button className="button secondary" onClick={() => { setRuleDraft(null); setCatalogueID(""); setRuleJSON(pretty(defaultRule())); }}>New rule</button>}</div>{!records.data ? <LoadState error={records.error} /> : <div className="log-record-list">{!records.data.items.length && <LoadState>No detection rules configured. Start from a reviewed catalogue definition.</LoadState>}{records.data.items.map((row) => <article className="log-record" key={row.id}><header><h3>{row.name}</h3><Status value={row.state} /></header><p>{text(row.definition?.description)}</p><dl className="log-inline-facts"><div><dt>Severity</dt><dd>{text(row.definition?.severity)}</dd></div><div><dt>Last execution</dt><dd>{row.last_execution_at ? dateLabel(text(row.last_execution_at), true) : "Not executed"}</dd></div><div><dt>Last match count</dt><dd>{number(row.last_match_count)}</dd></div></dl><p className="measurement-copy">Required telemetry: {Array.isArray(row.definition?.data_requirements) ? row.definition.data_requirements.join(", ") : "Not specified"}</p><div className="log-actions"><button className="button secondary" onClick={() => setHistoryPath(`${root}/rules/${row.id}/history`)}>Rule history</button>{canConfigure && row.state !== "archived" && <><button className="button secondary" disabled={busy || row.state === "enabled"} onClick={() => { setRuleDraft(row); setRuleJSON(pretty(row.definition)); setRuleSite(row.site); setCatalogueID(text(row.catalogue_id)); }}>Edit</button><button className="button secondary" disabled={busy} onClick={() => testRule(row)}>Test historical logs</button><button className="button secondary" disabled={busy || row.state !== "enabled" && (row.created_by === user.id || row.state !== "testing" || row.last_test_state !== "complete")} onClick={() => lifecycle("rules", row, row.state === "enabled" ? "disable" : "enable")}>{row.state === "enabled" ? "Disable" : "Independently enable"}</button><button className="button secondary" disabled={busy} onClick={() => mutate(`${root}/rules/${row.id}`, "DELETE", undefined, row.version)}>Archive</button></>}</div></article>)}</div>}{canConfigure && <><ReviewReason value={reviewReason} onChange={setReviewReason} /><div className="log-field-grid"><label>Test from · local time<input type="datetime-local" value={testFrom} onChange={(event) => setTestFrom(event.target.value)} /></label><label>Test to · local time<input type="datetime-local" value={testTo} onChange={(event) => setTestTo(event.target.value)} /></label></div><form className="log-card log-form" onSubmit={async (event) => { event.preventDefault(); try { const definition = JSON.parse(ruleJSON); if (await mutate(`${root}/rules${ruleDraft ? `/${ruleDraft.id}` : ""}`, ruleDraft ? "PUT" : "POST", { definition, site: ruleSite, catalogue_id: catalogueID }, ruleDraft?.version)) { setRuleDraft(null); setRuleJSON(""); } } catch { setError("Supply a valid JSON rule definition."); } }}><h3>{ruleDraft ? "Edit rule definition" : "Create rule from catalogue"}</h3><label>Reference definition<select value={catalogueID} onChange={(event) => { setCatalogueID(event.target.value); setRuleDraft(null); setTestResult(null); const definition = catalogue.data?.items.find((item) => item.id === event.target.value); setRuleJSON(pretty(definition || defaultRule())); }}><option value="">Custom deterministic rule</option>{catalogue.data?.items.map((item) => <option key={text(item.id)} value={text(item.id)}>{text(item.name)}</option>)}</select></label>{catalogue.error && <LoadState error={catalogue.error} />}<SiteField value={ruleSite} onChange={setRuleSite} sites={siteOptions} optional /><label>Versioned rule definition<textarea className="log-code-editor" rows={16} value={ruleJSON} onChange={(event) => setRuleJSON(event.target.value)} placeholder={pretty(defaultRule())} required spellCheck={false} /></label><p className="measurement-copy">Edit conditions, thresholds, grouping, time window, required fields, exceptions, sequence steps and cooldown explicitly. Save produces a draft that needs testing before approval.</p><button className="button primary" disabled={busy || !ruleJSON.trim()}>Save draft rule</button></form></>}{testResult && <section className="log-card"><header><h3>Historical test result</h3><Status value={testResult.coverage.state} /></header><p>{testResult.coverage.explanation}</p><LogMetrics values={[["Examined", testResult.examined], ["Eligible", testResult.eligible], ["Detections", testResult.detections.length], ["Late events excluded", testResult.ignored_late], ["Skewed events excluded", testResult.ignored_skewed]]} /><p>{testResult.complete ? "Complete test; no incidents or pages generated." : "Incomplete test; activation is blocked."}</p>{testResult.coverage.missing.length > 0 && <p>Missing data: {testResult.coverage.missing.join(", ")}</p>}<details><summary>Matched conditions and event references</summary><pre>{pretty(testResult.detections)}</pre></details></section>}</>}
    {tab === "saved" && <><div className="log-section-heading"><h2>Saved searches</h2><p>Queries preserve their owner and sharing scope; they grant no additional event access.</p></div>{!records.data ? <LoadState error={records.error} /> : <div className="log-record-list">{!records.data.items.length && <LoadState>No saved searches visible in this scope.</LoadState>}{records.data.items.map((row) => <article className="log-record" key={row.id}><header><h3>{row.name}{row.favorite === true ? " ★" : ""}</h3><Status value={text(row.sharing)} /></header><p>{text(row.description)}</p><code>{text(row.query) || "All events"}</code><p>Owner: {row.owner_id === user.id ? "You" : row.owner_id} · {row.site || "Workspace"}</p><p>Last execution: {row.last_execution_at ? dateLabel(text(row.last_execution_at), true) : "Not executed"}</p><div className="log-actions"><button className="button secondary" disabled={row.state === "archived"} onClick={() => { setSavedSearchID(row.id); setQuery(text(row.query)); setFilters({}); runSearch(undefined, text(row.query), {}, row.id); }}>Apply query</button>{canWrite && row.state !== "archived" && (row.owner_id === user.id || canConfigure) && <><button className="button secondary" onClick={() => setSavedDraft(row)}>Edit</button><button className="button secondary" disabled={busy} onClick={() => mutate(`${root}/saved-searches/${row.id}`, "PUT", savedBody(row, { favorite: row.favorite !== true }), row.version)}>{row.favorite === true ? "Remove favorite" : "Favorite"}</button><button className="button secondary" disabled={busy} onClick={() => mutate(`${root}/saved-searches/${row.id}`, "DELETE", undefined, row.version)}>Archive</button></>}</div></article>)}</div>}{canWrite && <SavedSearchForm key={savedDraft?.id || "new-search"} draft={savedDraft} query={query} sites={siteOptions} busy={busy} onSubmit={async (body) => { if (await mutate(`${root}/saved-searches${savedDraft ? `/${savedDraft.id}` : ""}`, savedDraft ? "PUT" : "POST", body, savedDraft?.version)) setSavedDraft(null); }} />}</>}
    {tab === "saved" && <section className="log-card"><header><h3>Recent searches</h3><span>Private execution history · current authorization applies</span></header>{!recentSearches.data ? <LoadState error={recentSearches.error} /> : !recentSearches.data.items.length ? <LoadState>No recorded searches visible in this scope.</LoadState> : recentSearches.data.items.map((row) => <article className="log-record" key={row.id}><header><h3><bdi className="technical-value" dir="ltr">{dateLabel(text(row.created_at), true)}</bdi></h3><button className="button secondary" onClick={() => applyRecentSearch(row)}>Replay query and interval</button></header><code>{text(row.query) || "All events"}</code><p><bdi className="technical-value" dir="ltr">{dateLabel(text(row.from), true)}</bdi> — <bdi className="technical-value" dir="ltr">{dateLabel(text(row.to), true)}</bdi></p><p>{number(row.result_count)} {row.count_exact === true ? "matching events" : "events returned; total not measured"} · {number(row.duration_ms)} ms</p></article>)}{recentSearches.data && <div className="log-pagination"><button className="button secondary" disabled={!recentTrail.length} onClick={() => { setRecentCursor(recentTrail[recentTrail.length - 1]); setRecentTrail(recentTrail.slice(0, -1)); }}>Previous searches</button><span>Page {recentTrail.length + 1}</span><button className="button secondary" disabled={!recentSearches.data.next_cursor} onClick={() => { setRecentTrail([...recentTrail, recentCursor]); setRecentCursor(recentSearches.data!.next_cursor!); }}>Next searches</button></div>}</section>}
    {tab === "investigation" && <><section className="log-card"><header><h2>Investigation timeline</h2><span>{selected.length} selected event references</span></header><form className="log-query-actions" onSubmit={(event) => { event.preventDefault(); setInvestigationID(incidentID.trim()); }}><label className="log-grow">Incident ID<input value={incidentID} onChange={(event) => setIncidentID(event.target.value)} list="log-incidents" required placeholder="Existing incident UUID" /></label><datalist id="log-incidents">{incidents.map((item) => <option key={item.id} value={item.id}>{item.summary || item.number}</option>)}</datalist><button className="button secondary">Read timeline</button>{onOpenIncident && investigationID && <button className="button secondary" type="button" onClick={() => onOpenIncident(investigationID)}>Open incident</button>}</form>{investigationID && (!investigation.data ? <LoadState error={investigation.error} /> : <><p>{investigation.data.complete ? "Complete authorized timeline" : "Incomplete timeline"} · <bdi className="technical-value" dir="ltr">{dateLabel(investigation.data.from, true)}</bdi> — <bdi className="technical-value" dir="ltr">{dateLabel(investigation.data.to, true)}</bdi></p><ol className="log-investigation-timeline">{investigation.data.items.map((item, index) => <li key={`${item.at}:${item.resource_id}:${index}`}><time>{dateLabel(item.at, true)}</time><strong>{item.kind.replaceAll("_", " ")}</strong><span>{item.action.replaceAll("_", " ")}</span><code>{item.resource_id}</code></li>)}</ol>{!investigation.data.items.length && <LoadState>No timeline records visible for this incident.</LoadState>}<LogEventTable events={investigation.data.events} onOpen={openInvestigationEvent} /></>)}</section>{canWrite && investigationID && <EvidenceForm eventIDs={selected} busy={busy} canPreserve={canConfigure} currentVersion={incident.data?.version} incidentError={incident.error} onLink={async (reason) => { if (await mutate(`${root}/investigations/${investigationID}/link`, "POST", { event_ids: selected, reason }, incident.data?.version)) setSelected([]); }} onPreserve={async (reason, custody) => { const result = await mutate<LogRecord>(`${root}/evidence`, "POST", { incident_id: investigationID, event_ids: selected, reason, custody_reference: custody }); if (result) { setSelected([]); setNotice(`Evidence preserved: ${result.id} · manifest ${text(result.manifest_sha256)}`); } }} />}<section className="log-card"><h3>Preserved evidence</h3>{!evidence.data ? <LoadState error={evidence.error} /> : !evidence.data.items.length ? <LoadState>No preserved evidence visible in this scope.</LoadState> : evidence.data.items.map((row) => <article className="log-record" key={row.id}><header><h3>{row.id}</h3><Status value={row.state} /></header><p>{number(row.event_count)} events · incident {text(row.incident_id)}</p><p className="log-hash">Manifest SHA-256 {text(row.manifest_sha256)}</p>{canAudit ? <button className="button secondary" disabled={busy} onClick={() => download(`${root}/evidence/${row.id}/download`, `aether-evidence-${row.id}.json`)}>Download authorized evidence</button> : <p>Evidence download requires administration, lead or audit permission.</p>}</article>)}</section></>}
    {listSection && records.data && <div className="log-pagination"><button className="button secondary" disabled={!metadataTrail.length} onClick={() => { setMetadataCursor(metadataTrail[metadataTrail.length - 1]); setMetadataTrail(metadataTrail.slice(0, -1)); }}>Previous records</button><span>Page {metadataTrail.length + 1}</span><button className="button secondary" disabled={!records.data.next_cursor} onClick={() => { setMetadataTrail([...metadataTrail, metadataCursor]); setMetadataCursor(records.data!.next_cursor!); }}>Next records</button></div>}
    {historyPath && <section className="log-card"><header><h3>Configuration history</h3><button className="icon-button" aria-label="Close configuration history" onClick={() => setHistoryPath(null)}><Icon name="close" /></button></header>{!history.data ? <LoadState error={history.error} /> : !history.data.items.length ? <LoadState>No retained configuration revisions.</LoadState> : <pre>{pretty(history.data.items)}</pre>}</section>}
  </section>;
}

function saveBlob(blob: Blob, filename: string) { const url = URL.createObjectURL(blob); const link = document.createElement("a"); link.href = url; link.download = filename; link.click(); setTimeout(() => URL.revokeObjectURL(url), 1000); }
export function LogEventTable({ events, columns = defaultLogColumns, widths = {}, onWidth, ascending, onTimestampSort, selected, onSelect, onOpen, onFilter }: { events: LogEvent[]; columns?: string[]; widths?: Record<string, number>; onWidth?: (field: string, width: number) => void; ascending?: boolean; onTimestampSort?: (ascending: boolean) => void; selected?: string[]; onSelect?: (id: string) => void; onOpen: (id: string) => void; onFilter?: (field: string, value: string) => void }) {
  const [sort, setSort] = useState<{ field: string; ascending: boolean } | null>(null);
  const [context, setContext] = useState<{ field: string; value: string; id: string } | null>(null);
  const drag = useRef<{ field: string; start: number; width: number } | null>(null);
  const pageSort = sort && columns.includes(sort.field) ? sort : null;
  const rows = pageSort ? [...events].sort((a,b) => {
    const left = logFieldValue(a, pageSort.field), right = logFieldValue(b, pageSort.field);
    const comparison = typeof left === "number" && typeof right === "number" ? left-right : logCell(left).localeCompare(logCell(right));
    return pageSort.ascending ? comparison : -comparison;
  }) : events;
  if (!events.length) return <LoadState>No stored events match this query and interval.</LoadState>;
  return <>{pageSort && <p className="measurement-copy" role="status">Sorting this returned page by {pageSort.field} · {pageSort.ascending ? "ascending" : "descending"}. Server pagination remains in event-time order. <button type="button" className="button subtle" onClick={() => setSort(null)}>Clear page sort</button></p>}{context && <div className="log-cell-context" role="group" aria-label="Log field context actions"><code>{context.field}: {context.value}</code><CopyField value={context.value} label="context field value"><span>Copy value</span></CopyField>{onFilter && pivotField(context.field) && context.value.length <= 1024 && <button type="button" className="button secondary" onClick={() => { onFilter(context.field, context.value); setContext(null); }}>Filter this value</button>}<button type="button" className="button secondary" onClick={() => { onOpen(context.id); setContext(null); }}>Open context event</button><button type="button" className="button subtle" onClick={() => setContext(null)}>Close field actions</button></div>}<div className="table-scroll log-table-scroll" tabIndex={0} role="region" aria-label="Log event results · scroll to view all columns" onKeyDown={e => { if (e.key === "Escape") setContext(null); }}><table className="log-events-table" aria-label="Log event results" style={Object.keys(widths).length ? { minWidth: columns.reduce((sum, field) => sum + (widths[field] || logColumnWidth(field)), onSelect ? 130 : 80) } : undefined}><colgroup>{onSelect && <col style={{ width: 48 }} />}{columns.map(field => <col key={field} style={widths[field] ? { width: widths[field] } : undefined} />)}<col style={{ width: 64 }} /></colgroup><thead><tr>{onSelect && <th scope="col">Select</th>}{columns.map((field) => {
    const direction = field === "timestamp" && onTimestampSort ? ascending : pageSort?.field === field ? pageSort.ascending : undefined;
    return <th scope="col" data-field={field} key={field} aria-sort={direction === undefined ? "none" : direction ? "ascending" : "descending"}><button type="button" className="log-column-sort" title={field === "timestamp" && onTimestampSort ? "Order all matching events by timestamp" : "Sort this returned page only"} onClick={() => { if (field === "timestamp" && onTimestampSort) { setSort(null); onTimestampSort(!ascending); } else setSort({ field, ascending: pageSort?.field === field ? !pageSort.ascending : true }); }}>{field.charAt(0).toUpperCase() + field.slice(1).replaceAll("_", " ")}{direction !== undefined && <span aria-hidden="true">{direction ? " ↑" : " ↓"}</span>}</button>{onWidth && <span role="separator" tabIndex={0} aria-orientation="vertical" aria-label={`Resize log column ${field}`} aria-valuenow={widths[field] || logColumnWidth(field)} aria-valuemin={field === "message" ? 220 : 100} aria-valuemax={800} className="log-column-resizer" onPointerDown={e => { e.preventDefault(); drag.current = { field, start: e.clientX, width: e.currentTarget.closest("th")!.getBoundingClientRect().width }; e.currentTarget.setPointerCapture(e.pointerId); }} onPointerMove={e => { if (drag.current?.field === field) onWidth(field, clampLogColumnWidth(field, drag.current.width + (e.clientX - drag.current.start) * (getComputedStyle(e.currentTarget).direction === "rtl" ? -1 : 1))); }} onPointerUp={() => { drag.current = null; }} onPointerCancel={() => { drag.current = null; }} onKeyDown={e => { const increment = e.key === "ArrowRight" ? 20 : e.key === "ArrowLeft" ? -20 : 0; if (increment) { e.preventDefault(); onWidth(field, clampLogColumnWidth(field, (widths[field] || logColumnWidth(field)) + increment)); } }} />}</th>;
  })}<th scope="col">Detail</th></tr></thead><tbody>{rows.map((event) => <tr key={event.event_id} data-severity={event.severity?.toLowerCase()}>{onSelect && <td><input type="checkbox" aria-label={`Select event ${event.event_id}`} checked={selected?.includes(event.event_id) || false} onChange={() => onSelect(event.event_id)} /></td>}{columns.map((field) => {
    const value = logFieldValue(event, field);
    const source = event.source_name || event.source_id;
    return <td key={field} data-field={field} onContextMenu={e => { if (value === undefined || value === null) return; e.preventDefault(); setContext({ field, value: typeof value === "object" ? JSON.stringify(value) : String(value), id: event.event_id }); }}>{field === "severity" ? <span title={logSeverityExplanation(event)}><Status value={event.severity} /></span> : field === "timestamp" || field === "received_timestamp" ? <time>{dateLabel(String(value),true)}</time> : field === "message" ? <button type="button" className="log-message-button log-message-preview" title="Expand full event message" onClick={() => onOpen(event.event_id)}><LogText value={event.message} /></button> : field === "hostname" ? <span className="log-host-cell" title={event.hostname ? `${source ? `${source} · ` : ""}${event.hostname}` : "Hostname unavailable"}>{source && <span className="log-host-source">{source}</span>}{event.hostname && <>{source && <span aria-hidden="true"> · </span>}{onFilter ? <button type="button" className="log-host-pivot" aria-label={`Filter hostname: ${event.hostname}`} onClick={() => onFilter(field, event.hostname)}>{event.hostname}</button> : event.hostname}</>}{!event.hostname && !source && "Unknown host"}</span> : <span title={logCell(value)}>{onFilter && pivotField(field) && value ? <button type="button" className="log-message-button" aria-label={`Filter ${field}: ${logCell(value)}`} onClick={() => onFilter(field, String(value))}>{logCell(value)}</button> : logCell(value)}</span>}</td>;
  })}<td><button type="button" className="button subtle" onClick={() => onOpen(event.event_id)} aria-label={`Open event ${event.event_id}`}>Open</button></td></tr>)}</tbody></table></div></>;
}

function ReviewReason({ value, onChange }: { value: string; onChange: (value: string) => void }) { return <label className="log-review-reason">Configuration review reason<input value={value} maxLength={2048} onChange={(event) => onChange(event.target.value)} placeholder="Required for activation or disabling" /></label>; }
function SiteField({ value, onChange, sites, optional = false }: { value: string; onChange: (value: string) => void; sites: string[]; optional?: boolean }) { const id = useId(); return <label>Site<input value={value} onChange={(event) => onChange(event.target.value)} list={id} maxLength={256} required={!optional} placeholder={optional ? "Workspace, if permitted" : "Required source site"} /><datalist id={id}>{sites.map((site) => <option key={site}>{site}</option>)}</datalist></label>; }
function SourceForm({ draft, sites, assets = [], busy, onSubmit }: { draft: LogRecord | null; sites: string[]; assets?: Entity[]; busy: boolean; onSubmit: (body: unknown) => Promise<void> }) {
  const assetListId = useId();
  const [name, setName] = useState(text(draft?.name)), [type, setType] = useState(text(draft?.source_type) || "linux"), [site, setSite] = useState(draft?.site || sites[0] || ""), [zone, setZone] = useState(text(draft?.timezone) || "UTC"), [asset, setAsset] = useState(text(draft?.asset_id)), [description, setDescription] = useState(text(draft?.description)), [capabilities, setCapabilities] = useState(Array.isArray(draft?.data_capabilities) ? draft.data_capabilities.join(", ") : ""), [redactions, setRedactions] = useState(pretty(draft?.redactions || [])), [error, setError] = useState("");
  const [profile, setProfile] = useState<NetworkProfile>((draft?.network_profile as NetworkProfile) || emptyNetworkProfile());
  const network = type === "zeek" || type === "suricata";
  return <form className="log-card log-form" onSubmit={async (event) => { event.preventDefault(); setError(""); try { const rules = JSON.parse(redactions); if (!Array.isArray(rules)) throw new Error(); await onSubmit({ name, source_type: type, site, timezone: zone, asset_id: asset, description, data_capabilities: capabilities.split(",").map((value) => value.trim()).filter(Boolean), redactions: rules, ...(network ? { network_profile: { ...profile, observed_asset_ids: profile.observed_asset_ids.map((v) => v.trim()).filter(Boolean), declared_paths: profile.declared_paths.map((v) => v.trim()).filter(Boolean) } } : {}) }); } catch { setError("Redaction configuration must be a JSON array."); } }}><h3>{draft ? "Edit source configuration" : "Register a source"}</h3>{error && <LoadState error={error} />}<div className="log-field-grid"><label>Source name<input value={name} maxLength={120} onChange={(event) => setName(event.target.value)} required /></label><label>Source type<select value={type} onChange={(event) => setType(event.target.value)}>{["linux", "journald", "syslog", "application", "firewall", "network", "zeek", "suricata"].map((value) => <option key={value}>{value}</option>)}</select></label><SiteField value={site} onChange={setSite} sites={sites} /><label>Source timezone<input value={zone} onChange={(event) => setZone(event.target.value)} placeholder="Africa/Tripoli" /></label><label>Associated asset<input value={asset} list={assets.length ? assetListId : undefined} onChange={(event) => setAsset(event.target.value)} placeholder={assets.length ? "Search asset or enter UUID" : "Optional existing asset UUID"} />{assets.length > 0 && <datalist id={assetListId}>{assets.map((item) => <option key={item.id} value={item.id}>{String(item.name || item.hostname || item.ip || item.id)}{item.site ? ` · ${String(item.site)}` : ""}</option>)}</datalist>}</label><label>Verified data capabilities<input value={capabilities} onChange={(event) => setCapabilities(event.target.value)} placeholder="linux.ssh_auth, linux.sudo_auth" /></label></div>{network && <NetworkProfileFields profile={profile} onChange={setProfile} />}<label>Description<textarea value={description} maxLength={2048} onChange={(event) => setDescription(event.target.value)} /></label><details><summary>Masking rules · JSON / RE2</summary><label>Redaction configuration<textarea className="log-code-editor" rows={5} value={redactions} onChange={(event) => setRedactions(event.target.value)} spellCheck={false} /></label></details><p className="measurement-copy">Capabilities declare installed collection coverage. They must be verified against actual host logs. A credential is displayed once for a new source; another authorized reviewer enables ingestion.</p><button className="button primary" disabled={busy}>Save source draft</button></form>;
}
function savedBody(row: LogRecord, changes: Record<string, unknown> = {}) { return { name: row.name, description: row.description || "", query: row.query || "", site: row.site, sharing: row.sharing, favorite: row.favorite === true, ...changes }; }
function SavedSearchForm({ draft, query: currentQuery, sites, busy, onSubmit }: { draft: LogRecord | null; query: string; sites: string[]; busy: boolean; onSubmit: (body: unknown) => Promise<void> }) {
  const [name, setName] = useState(text(draft?.name)), [description, setDescription] = useState(text(draft?.description)), [query, setQuery] = useState(draft ? text(draft.query) : currentQuery), [site, setSite] = useState(draft?.site || sites[0] || ""), [sharing, setSharing] = useState(text(draft?.sharing) || "private"), [favorite, setFavorite] = useState(draft?.favorite === true);
  return <form className="log-card log-form" onSubmit={async (event) => { event.preventDefault(); await onSubmit({ name, description, query, site, sharing, favorite }); }}><h3>{draft ? "Edit saved search" : "Save a query"}</h3><div className="log-field-grid"><label>Search name<input value={name} onChange={(event) => setName(event.target.value)} maxLength={120} required /></label><label>Sharing<select value={sharing} onChange={(event) => setSharing(event.target.value)}><option value="private">Private to owner</option><option value="workspace">Workspace</option></select></label><SiteField value={site} onChange={setSite} sites={sites} optional /><label className="log-checkbox"><input type="checkbox" checked={favorite} onChange={(event) => setFavorite(event.target.checked)} />Favorite</label></div><label>Description<textarea value={description} onChange={(event) => setDescription(event.target.value)} maxLength={2048} /></label><label>Saved AETHER query<input value={query} onChange={(event) => setQuery(event.target.value)} maxLength={4096} spellCheck={false} /></label><button className="button primary" disabled={busy}>Save search</button></form>;
}
function EvidenceForm({ eventIDs, busy, currentVersion, canPreserve, incidentError, onLink, onPreserve }: { eventIDs: string[]; busy: boolean; currentVersion?: number; canPreserve: boolean; incidentError?: string; onLink: (reason: string) => Promise<void>; onPreserve: (reason: string, custody: string) => Promise<void> }) {
  const [reason, setReason] = useState(""), [custody, setCustody] = useState("");
  return <section className="log-card log-form"><h3>Supporting logs and preserved evidence</h3>{incidentError && <LoadState error={incidentError} />}<p>{eventIDs.length} selected event references. Linking keeps incident context; preservation snapshots exact originals into protected evidence.</p><label>Investigation reason<textarea value={reason} maxLength={2048} onChange={(event) => setReason(event.target.value)} /></label><label>Custody reference<input value={custody} onChange={(event) => setCustody(event.target.value)} placeholder="Case or acquisition reference" /></label><div className="log-actions"><button className="button secondary" disabled={busy || !eventIDs.length || !reason.trim() || !currentVersion} onClick={() => onLink(reason)}>Link to current incident</button><button className="button primary" disabled={!canPreserve || busy || !eventIDs.length || !reason.trim() || !custody.trim()} onClick={() => onPreserve(reason, custody)}>Preserve original evidence</button></div><p className="measurement-copy">Evidence acquisition requires administrator or lead permission. Hashes verify consistency against a trusted manifest. They do not establish source truthfulness. Ordinary log expiry must retain preserved evidence.</p></section>;
}
function defaultRule() { return { name: "Repeated application errors", description: "Configured count of application errors in a five-minute window.", type: "count", query: "severity:error", conditions: [], group_by: ["hostname"], threshold: 5, window_seconds: 300, interval_seconds: 60, cooldown_seconds: 300, allowed_lateness_seconds: 120, severity: "warning", data_requirements: ["application.errors"], required_fields: ["hostname"], false_positive_notes: "Review expected retries and approved maintenance.", create_incident: false }; }
