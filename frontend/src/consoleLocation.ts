import { validOperatorFilter } from "./OperatorQueueTools";
import { useEffect, useRef, useState } from "react";
import type { Membership } from "./api";
import { canReadWorkspace, navigation, visibleDestinations, type View } from "./navigation";

export type SortKey = "priority" | "age" | "owner" | "updated" | "deadline" | "id";
export type ConsoleLocation = { workspace: string; view: View; search: string; filter: string; sort: SortKey; record: string; cursor: string; trail: string[]; panelWidth: number; dashboard?: string };
export function consoleAuthorityKey(actor: string, workspace: string, member: Membership | undefined): string {
  return JSON.stringify([actor, workspace, member?.role ?? null, member?.state ?? null, member?.sites ?? null]);
}
export function consolePageScope(authority: string, collection: string, cursor: string, search: string, filter: string, sort: SortKey): string {
  return JSON.stringify([authority, collection, cursor, search, filter, sort]);
}
export function investigationWidth(value: number): number { return Number.isFinite(value) ? Math.max(300, Math.min(760, Math.round(value / 20) * 20)) : 420; }
const uuid = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;
const validCursor = (value: string) => value === "" || uuid.test(value) || /^q1\.[A-Za-z0-9_-]{1,4093}$/.test(value);
const trailBudget = 6000;
const noRecords: View[] = ["audit", "platform", "quarantine", "lifecycle", "retention", "reports", "monitoring_templates", "metrics", "logs", "dashboards", "service_dashboard", "collection_dashboard", "response_dashboard", "infrastructure", "custom_dashboards", "topology", "sentinel", "flows", "network"];
export const recordCollection = (view: View) => noRecords.includes(view) ? null : view === "overview" ? "alerts" : view;
export function validSort(view: View, sort: string): SortKey {
  const choices = ["priority", "age", "owner", "updated", "id", ...(recordCollection(view) === "alerts" ? ["deadline"] : [])];
  return choices.includes(sort) ? sort as SortKey : "priority";
}
export function boundedSearch(value: string): string {
  if (value.includes("\0")) return "";
  const encoder = new TextEncoder();
  const decoder = new TextDecoder();
  let result = "", bytes = 0;
  for (const character of value) {
    const encoded = encoder.encode(character);
    const size = encoded.length;
    if (bytes + size > 256) break;
    result += decoder.decode(encoded); bytes += size;
  }
  return result;
}
export function validFilter(view: View, filter: string): string {
  const choices = view === "overview" || view === "alerts" ? ["all", "unacknowledged", "critical", "recovered"] : view === "problems" ? ["all", "investigating", "verification", "known-error", "closed"] : ["all"];
  return choices.includes(filter) || validOperatorFilter(view,filter) ? filter : "all";
}
export function readConsoleLocation(query: string, members: Membership[]): ConsoleLocation {
  const params = new URLSearchParams(query);
  const readable = members.filter(canReadWorkspace);
  const member = readable.find((row) => row.id === params.get("workspace")) || readable[0];
  const requestedScope = !params.get("workspace") || member?.id === params.get("workspace");
  const view = visibleDestinations(navigation, member).find((row) => row.id === params.get("view"))?.id || "overview";
  const cursor = params.get("cursor") || "";
  const record = params.get("record") || "";
  const trail = params.get("trail") ? params.get("trail")!.split(",").map((value) => value === "_" ? "" : value) : [];
  return {
    workspace: member?.id || "", view,
    ...(requestedScope && view === "custom_dashboards" && uuid.test(params.get("dashboard") || "") ? { dashboard: params.get("dashboard")! } : {}),
    search: requestedScope ? boundedSearch(params.get("q") || "") : "",
    filter: requestedScope ? validFilter(view, params.get("filter") || "all") : "all",
    sort: requestedScope && recordCollection(view) ? validSort(view, params.get("sort") || (uuid.test(cursor) ? "id" : "priority")) : "priority",
    record: requestedScope && recordCollection(view) && uuid.test(record) ? record : "",
    cursor: requestedScope && recordCollection(view) && validCursor(cursor) ? cursor : "",
    trail: requestedScope && recordCollection(view) && cursor && validCursor(cursor) && trail.length <= 100 && cursor.length + trail.join(",").length <= trailBudget && trail.every(validCursor) ? trail : [],
    panelWidth: params.has("panel_width") && /^\d{3}$/.test(params.get("panel_width") || "") ? investigationWidth(Number(params.get("panel_width"))) : 420,
  };
}
export function consoleQuery(state: ConsoleLocation): string {
  const params = new URLSearchParams({ workspace: state.workspace, view: state.view });
  if (state.view === "custom_dashboards" && uuid.test(state.dashboard || "")) params.set("dashboard", state.dashboard!);
  if (state.search) params.set("q", state.search);
  if (state.filter !== "all") params.set("filter", state.filter);
  if (recordCollection(state.view)) params.set("sort", state.sort);
  if (state.record) params.set("record", state.record);
  if (state.cursor) params.set("cursor", state.cursor);
  if (state.trail.length) params.set("trail", state.trail.map((cursor) => cursor || "_").join(","));
  if (state.panelWidth !== 420) params.set("panel_width", String(state.panelWidth));
  return `?${params}`;
}
export function changeQuery(state: ConsoleLocation, changes: Partial<Pick<ConsoleLocation, "search" | "filter" | "sort">>): ConsoleLocation {
  return { ...state, ...changes, search: boundedSearch(changes.search ?? state.search), filter: validFilter(state.view, changes.filter ?? state.filter), sort: validSort(state.view, changes.sort ?? state.sort), cursor: "", trail: [] };
}
export function turnPage(state: ConsoleLocation, direction: "previous" | "next", cursor = ""): ConsoleLocation {
  if (direction === "previous") {
    const trail = [...state.trail];
    return { ...state, cursor: trail.pop() || "", trail, record: "" };
  }
  if (!cursor || !validCursor(cursor)) return state;
  const trail = [...state.trail, state.cursor].slice(-100);
  while (trail.length && cursor.length + trail.join(",").length > trailBudget) trail.shift();
  return { ...state, cursor, trail, record: "" };
}

export type SavedQuery = { view: View; search: string; filter: string; sort: SortKey };
export function restoreSavedQuery(state: ConsoleLocation, query: SavedQuery, members: Membership[]): ConsoleLocation | null {
  const member = members.find((item) => item.id === state.workspace && canReadWorkspace(item));
  if (!member || !visibleDestinations(navigation, member).some((item) => item.id === query.view)) return null;
  return { ...state, view: query.view, search: boundedSearch(query.search), filter: validFilter(query.view, query.filter), sort: validSort(query.view, query.sort), cursor: "", trail: [], record: "" };
}

// URLs hold lookup state only. Entity bodies, optimistic versions and drafts
// are fetched again under current server authority, never restored from a URL.
export function useConsoleLocation(members: Membership[]) {
  const [state, setState] = useState(() => readConsoleLocation(location.search, members));
  const current = useRef(state); current.current = state;
  const memberRef = useRef(members); memberRef.current = members;
  const views = useRef(new Map<string, ConsoleLocation>());
  const key = (value: ConsoleLocation) => `${value.workspace}:${value.view}`;
  function commit(next: ConsoleLocation, mode: "push" | "replace" = "replace") {
    current.current = next;
    views.current.set(key(next), next);
    const url = `${location.pathname}${consoleQuery(next)}${location.hash}`;
    if (url !== `${location.pathname}${location.search}${location.hash}`) history[mode === "push" ? "pushState" : "replaceState"]({}, "", url);
    setState(next);
  }
  useEffect(() => {
    history.replaceState({}, "", `${location.pathname}${consoleQuery(current.current)}${location.hash}`);
    const restore = () => {
      const next = readConsoleLocation(location.search, memberRef.current);
      current.current = next;
      views.current.set(key(next), next);
      setState(next);
    };
    window.addEventListener("popstate", restore);
    return () => window.removeEventListener("popstate", restore);
  }, []);
  function navigate(view: View, workspace = current.current.workspace) {
    views.current.set(key(current.current), current.current);
    const next = views.current.get(`${workspace}:${view}`) || { workspace, view, search: "", filter: "all", sort: "priority" as SortKey, record: "", cursor: "", trail: [], panelWidth: current.current.panelWidth };
    commit(next, "push");
  }
  return {
    state,
    setView: (view: View) => navigate(view),
    setWorkspace: (workspace: string) => navigate(current.current.view, workspace),
    setSearch: (search: string) => commit(changeQuery(current.current, { search })),
    setFilter: (filter: string) => commit(changeQuery(current.current, { filter })),
    setSort: (sort: SortKey) => commit(changeQuery(current.current, { sort })),
    restoreQuery: (query: SavedQuery) => {
      const next = restoreSavedQuery(current.current, query, memberRef.current);
      if (!next) return false;
      commit(next, "push");
      return true;
    },
    restoreSharedQuery: (query: SavedQuery & { panelWidth: number }) => {
      const next = restoreSavedQuery(current.current, query, memberRef.current);
      if (!next || investigationWidth(query.panelWidth) !== query.panelWidth) return false;
      commit({ ...next, panelWidth: query.panelWidth }, "push");
      return true;
    },
    select: (record: string) => commit({ ...current.current, record }, "push"),
    selectDashboard: (dashboard: string) => commit({ ...current.current, view: "custom_dashboards", dashboard: uuid.test(dashboard) ? dashboard : undefined, record: "", cursor: "", trail: [] }, "push"),
    open: (view: View, record: string) => {
      views.current.set(key(current.current), current.current);
      const next = views.current.get(`${current.current.workspace}:${view}`) || { ...current.current, view, search: "", filter: "all", cursor: "", trail: [] };
      commit({ ...next, record }, "push");
    },
    nextPage: (cursor: string) => commit(turnPage(current.current, "next", cursor), "push"),
    previousPage: () => commit(turnPage(current.current, "previous"), "push"),
    firstPage: () => commit(changeQuery(current.current, {})),
    setPanelWidth: (width: number) => commit({ ...current.current, panelWidth: investigationWidth(width) }),
  };
}
