import type { AuthConfig, Snapshot } from "./api";
import { groups, routes } from "./routes";

export type NavigationPreferences = { version: 1; collapsed: boolean; closedGroups: string[] };
export function parseNavigationPreferences(raw: string | null): NavigationPreferences {
  if (raw === null) return { version: 1, collapsed: false, closedGroups: [] };
  if (raw.length > 2048) throw new Error("Navigation preferences exceed their browser storage limit.");
  const value: unknown = JSON.parse(raw);
  if (!value || typeof value !== "object" || Array.isArray(value)) throw new Error("Navigation preferences are invalid.");
  const record = value as Record<string, unknown>;
  if (record.version !== 1 || typeof record.collapsed !== "boolean" || !Array.isArray(record.closedGroups) ||
      record.closedGroups.length > groups.length || !record.closedGroups.every(group => typeof group === "string" && groups.includes(group))) {
    throw new Error("Navigation preferences are invalid.");
  }
  return { version: 1, collapsed: record.collapsed, closedGroups: [...new Set(record.closedGroups as string[])] };
}

export function findPages(query: string) {
  const normalized = query.slice(0, 128).normalize("NFKC").trim().toLowerCase();
  const words = normalized.split(/\s+/).filter(Boolean);
  return routes.filter(route => words.every(word => `${route.label} ${route.group} ${route.description} ${route.id}`.toLowerCase().includes(word)))
    .sort((a, b) => Number(b.label.toLowerCase() === normalized) - Number(a.label.toLowerCase() === normalized));
}

export function environmentState(config: Pick<AuthConfig, "development" | "training_data">) {
  if (config.training_data === true) return { label: "Training data", detail: "The backend reports seeded training data. This is not operational evidence.", state: "training" };
  if (config.development === true) return { label: "Development", detail: "The backend reports development mode. Deployment qualification is separate.", state: "development" };
  return { label: "Environment unspecified", detail: "The API does not name this deployment environment. Production status is not inferred.", state: "unspecified" };
}

export function shellSnapshotState(loading: boolean, error: string, snapshot: Snapshot | null, online: boolean) {
  if (!online) return { label: "Browser offline", state: "offline", detail: "Browser connectivity is offline. Collection and stored telemetry health remain separate." };
  if (error) return { label: "Snapshot unavailable", state: "unavailable", detail: "The current shell read failed. No infrastructure or ingestion status is inferred." };
  if (loading) return { label: "Reading snapshot", state: "reading", detail: "The permitted workspace snapshot is being read." };
  if (!snapshot) return { label: "No snapshot", state: "unknown", detail: "No permitted workspace snapshot is available." };
  if (typeof snapshot.server_time !== "string" || !Number.isFinite(Date.parse(snapshot.server_time))) {
    return { label: "Snapshot clock unknown", state: "unknown", detail: "The snapshot clock is missing or invalid; freshness remains unknown." };
  }
  return { label: "Manual snapshot", state: "manual", detail: "The shell uses explicit snapshot refresh. It is not subscribed to the live stream. Page-specific updates and telemetry health are independent." };
}

export function snapshotCount(snapshot: Snapshot | null, key: string): number | null {
  const value = snapshot?.counts?.[key];
  return typeof value === "number" && Number.isSafeInteger(value) && value >= 0 ? value : null;
}

export const routeIconNames: Readonly<Record<string, string>> = Object.freeze({
  overview: "overview", dashboards: "layers", custom_dashboards: "bookmark", wallboard: "screen",
  alerts: "bell", incidents: "flag", investigation: "focus", response_dashboard: "workflow",
  notifications: "inbox", oncall_schedules: "calendar", handovers: "handover", maintenance: "tool", notification_routes: "route",
  assets: "server", infrastructure: "activity", inventory_candidates: "scan", flows: "flow", network: "shield",
  metrics: "chart", logs: "logs", log_dashboard: "bars", anomalies: "wave", sources: "database", detection_rules: "filter",
  anomaly_detectors: "sliders", baselines: "trend", saved_searches: "search", collection_dashboard: "signal", connectors: "plug",
  forwarders: "send", monitoring_templates: "template", quarantine: "quarantine", service_dashboard: "grid", services: "layers", topology: "network",
  runbooks: "book", problems: "wrench", reports: "report", audit: "history", policies: "policy", retention: "archive", lifecycle: "cycle", platform: "terminal",
});

export const iconPaths: Readonly<Record<string, string>> = Object.freeze({
  overview: "M3 3h7v7H3z M14 3h7v7h-7z M3 14h7v7H3z M14 14h7v7h-7z",
  layers: "m12 3 9 5-9 5-9-5 9-5z M3 12l9 5 9-5 M3 16l9 5 9-5",
  bookmark: "M6 3h12v18l-6-4-6 4V3z", screen: "M3 4h18v13H3z M8 21h8 M12 17v4",
  bell: "M6 8a6 6 0 0 1 12 0c0 7 3 7 3 9H3c0-2 3-2 3-9 M10 21h4",
  flag: "M5 21V3 M5 4c5-4 9 4 15 0v10c-6 4-10-4-15 0",
  focus: "M8 3H3v5 M16 3h5v5 M21 16v5h-5 M8 21H3v-5 M8 12a4 4 0 1 0 8 0 4 4 0 1 0-8 0",
  workflow: "M3 3h6v6H3z M15 15h6v6h-6z M9 6h7a2 2 0 0 1 2 2v7 M3 18h12",
  inbox: "M4 4h16l2 12v4H2v-4L4 4z M2 15h6l2 3h4l2-3h6", calendar: "M3 5h18v16H3z M7 2v6 M17 2v6 M3 10h18 M7 14h3 M14 14h3 M7 18h3",
  handover: "M3 7h16l-4-4 M21 17H5l4 4 M19 7l-4 4 M5 17l4-4",
  tool: "M14 6a5 5 0 0 0-7 6L2 17l5 5 5-5a5 5 0 0 0 6-7l-4 4-4-4 4-4z",
  route: "M5 3a2 2 0 1 0 0 4 2 2 0 1 0 0-4 M19 17a2 2 0 1 0 0 4 2 2 0 1 0 0-4 M5 7v6a3 3 0 0 0 3 3h8a3 3 0 1 0 0-6H9",
  server: "M3 3h18v7H3z M3 14h18v7H3z M7 6h1 M7 17h1 M16 6h2 M16 17h2",
  activity: "M2 12h4l3-8 6 16 3-8h4", scan: "M7 3H3v4 M17 3h4v4 M21 17v4h-4 M7 21H3v-4 M8 12a4 4 0 1 0 8 0 4 4 0 1 0-8 0 M12 12l5-5",
  flow: "M3 7h18l-4-4 M21 17H3l4 4 M21 7l-4 4 M3 17l4-4", shield: "m12 2 9 4v6c0 5-5 8-9 10-4-2-9-5-9-10V6l9-4z M8 12l3 3 5-6",
  chart: "M3 3v18h18 M7 16l4-6 4 3 5-7", logs: "M4 4h16v17H4z M8 8h8 M8 12h8 M8 16h5",
  bars: "M3 21h18 M5 18v-6h3v6 M11 18V7h3v11 M17 18V3h3v15", wave: "M2 12h3l3-7 4 14 4-14 3 7h3",
  database: "M3 6c0-5 18-5 18 0s-18 5-18 0 M3 6v12c0 5 18 5 18 0V6 M3 12c0 5 18 5 18 0",
  filter: "M3 3h18l-7 9v8l-4 2V12L3 3z", sliders: "M5 3v18 M12 3v18 M19 3v18 M2 8h6 M9 15h6 M16 7h6",
  trend: "M3 17l6-6 4 3 8-9 M15 5h6v6 M3 21h18", search: "M10 3a7 7 0 1 0 0 14 7 7 0 1 0 0-14 M15 15l6 6",
  signal: "M3 17h2v4H3z M8 12h2v9H8z M13 7h2v14h-2z M18 2h2v19h-2z", plug: "M8 3v5 M16 3v5 M5 8h14v4a7 7 0 0 1-14 0V8z M12 19v3",
  send: "m2 3 20 9-20 9 4-9-4-9z M6 12h16", template: "M3 3h18v18H3z M3 8h18 M9 8v13",
  quarantine: "m12 2 10 5v10l-10 5-10-5V7l10-5z M12 7v6 M12 17h.01", grid: "M4 4h6v6H4z M14 4h6v6h-6z M4 14h6v6H4z M14 14h6v6h-6z",
  network: "M9 2h6v6H9z M2 16h6v6H2z M16 16h6v6h-6z M12 8v4 M5 16v-4h14v4", book: "M3 3h7l2 2 2-2h7v17h-7l-2 2-2-2H3V3z M12 5v17",
  wrench: "M3 6h18 M3 12h12 M3 18h8 M18 14l4 4-4 4 M14 18h8", report: "M5 2h10l4 4v16H5V2z M14 2v5h5 M9 11h6 M9 15h6 M9 19h4",
  history: "M3 11a9 9 0 1 1 2 7 M3 4v7h7 M12 7v6l4 2", policy: "M4 3h16v18H4z M8 7h8 M8 12l2 2 5-5 M8 18h8",
  archive: "M2 3h20v5H2z M4 8v13h16V8 M9 12h6", cycle: "M3 10a9 9 0 0 1 16-5l2 3 M21 2v6h-6 M21 14a9 9 0 0 1-16 5l-2-3 M3 22v-6h6",
  terminal: "M2 3h20v18H2z M6 8l4 4-4 4 M13 16h5", menu: "M3 6h18 M3 12h18 M3 18h18", close: "M5 5l14 14 M19 5 5 19",
  collapse: "M3 3h18v18H3z M8 3v18 M16 9l-3 3 3 3", expand: "M3 3h18v18H3z M8 3v18 M13 9l3 3-3 3", chevron: "m8 10 4 4 4-4",
  sun: "M8 12a4 4 0 1 0 8 0 4 4 0 1 0-8 0 M12 1v3 M12 20v3 M1 12h3 M20 12h3 M4 4l2 2 M18 18l2 2 M4 20l2-2 M18 6l2-2",
  moon: "M20 14A8 8 0 0 1 10 4a8 8 0 1 0 10 10z", logout: "M9 3H3v18h6 M9 12h12 M17 8l4 4-4 4", refresh: "M20 7a9 9 0 1 0 1 9 M21 2v6h-6",
});
