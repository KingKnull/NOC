import { intentBounds, validIntent, LOG_MAX_WINDOW_MS, type WindowIntent } from "./evidenceWindow";

export type LogInvestigationState = {
  tab: "dashboard" | "explorer" | "sources" | "rules" | "saved" | "investigation" | "anomalies" | "baselines" | "detectors";
  query: string;
  filters: Record<string, string>;
  savedSearchID: string;
  range: string;
  from: string;
  to: string;
  caseSensitive: boolean;
  ascending: boolean;
  parameters: string;
  pageTrail: string[];
  selected: string[];
  eventID: string;
  incidentID: string;
  investigationID: string;
};

// Whitelist intent and references. Results, original bytes, credentials and
// preservation manifests must always be fetched through current authorization.
function copyState(value: LogInvestigationState): LogInvestigationState {
  return {
    tab: value.tab, query: value.query, filters: { ...value.filters },
    savedSearchID: value.savedSearchID, range: value.range, from: value.from, to: value.to,
    caseSensitive: value.caseSensitive, ascending: value.ascending,
    parameters: value.parameters, pageTrail: [...value.pageTrail],
    selected: [...value.selected], eventID: value.eventID,
    incidentID: value.incidentID, investigationID: value.investigationID,
  };
}

// A single in-memory authority, not a cross-workspace history or browser cache.
// Old asynchronous callbacks cannot repopulate a new authority's session.
export class LogInvestigationSession {
  private authority = "";
  private state: LogInvestigationState | null = null;
  enter(authority: string) {
    if (this.authority !== authority) {
      this.authority = authority;
      this.state = null;
    }
  }
  read(authority: string): LogInvestigationState | null {
    return authority && authority === this.authority && this.state ? copyState(this.state) : null;
  }
  remember(authority: string, state: LogInvestigationState) {
    if (authority && authority === this.authority) this.state = copyState(state);
  }
}

export function localLogTime(date: Date): string {
  return new Date(date.getTime() - date.getTimezoneOffset() * 60_000).toISOString().slice(0, 16);
}

// datetime-local's minute presentation must not round an unchanged applied
// interval on resubmission. Preserve the original timestamp strings verbatim.
export function exactLogInterval(from: string, to: string, previous: string): { from: string; to: string } {
  const params = new URLSearchParams(previous);
  const oldFrom = params.get("from") || "", oldTo = params.get("to") || "";
  const oldStart = new Date(oldFrom), oldEnd = new Date(oldTo);
  if (Number.isFinite(oldStart.getTime()) && Number.isFinite(oldEnd.getTime()) && oldEnd > oldStart && localLogTime(oldStart) === from && localLogTime(oldEnd) === to) {
    return { from: oldFrom, to: oldTo };
  }
  const start = new Date(from), end = new Date(to);
  if (!Number.isFinite(start.getTime()) || !Number.isFinite(end.getTime()) || end <= start) throw new Error("Select a valid positive time interval.");
  return { from: start.toISOString(), to: end.toISOString() };
}

// The incident timeline API returns event references, not global search bounds.
// Preserve a containing applied window; otherwise use explicit ±5s context.
export function incidentEventSearch(id: string, timestamp: string, previous: string): string {
  const at = Date.parse(timestamp);
  if (!Number.isFinite(at)) throw new Error("The incident event has no valid timestamp.");
  const params = new URLSearchParams(previous);
  const from = Date.parse(params.get("from") || ""), to = Date.parse(params.get("to") || "");
  if (!Number.isFinite(from) || !Number.isFinite(to) || at < from || at >= to) {
    params.set("from", new Date(at - 5000).toISOString());
    params.set("to", new Date(at + 5000).toISOString());
  }
  params.set("q", `event_id:${JSON.stringify(id)}`);
  params.set("limit", "100"); params.set("case_sensitive", "false"); params.set("ascending", "false");
  params.delete("cursor"); params.delete("saved_search_id"); params.delete("as_of");
  return params.toString();
}

export function pivotLogInvestigation(current: LogInvestigationState | null, kind: "asset" | "incident", id: string, intent: WindowIntent | null, now = Date.now()): LogInvestigationState {
  if (!/^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i.test(id)) throw new Error("Invalid investigation reference.");
  const valid = validIntent(intent, LOG_MAX_WINDOW_MS);
  if (intent && !valid) throw new Error("Invalid investigation interval.");
  let bounds = valid ? intentBounds(valid, now) : null;
  if (current?.parameters) {
    const params = new URLSearchParams(current.parameters);
    const applied = validIntent({ kind: "absolute", from: params.get("from"), to: params.get("to") }, LOG_MAX_WINDOW_MS);
    if (applied?.kind !== "absolute") throw new Error("Invalid applied investigation interval.");
    // Histogram and event pivots can narrow the search after the shared tool
    // intent was remembered. The actual applied bounds remain authoritative.
    bounds = { from: applied.from, to: applied.to };
  }
  const from = bounds?.from || new Date(now - 24 * 3_600_000).toISOString();
  const to = bounds?.to || new Date(now).toISOString();
  const state: LogInvestigationState = current ? copyState(current) : {
    tab: "explorer", query: "", filters: {}, savedSearchID: "", range: "custom",
    from: localLogTime(new Date(from)), to: localLogTime(new Date(to)),
    caseSensitive: false, ascending: false, parameters: "", pageTrail: [],
    selected: [], eventID: "", incidentID: "", investigationID: "",
  };
  if (kind === "incident") return { ...state, tab: "investigation", incidentID: id, investigationID: id };
  const query = `asset_id:${JSON.stringify(id)}`;
  const parameters = new URLSearchParams({ q: query, from, to, limit: "100", case_sensitive: "false", ascending: "false" }).toString();
  return { ...state, tab: "explorer", query, filters: {}, savedSearchID: "", range: "custom",
    from: localLogTime(new Date(from)), to: localLogTime(new Date(to)), parameters,
    caseSensitive: false, ascending: false, pageTrail: [], selected: [], eventID: "" };
}
