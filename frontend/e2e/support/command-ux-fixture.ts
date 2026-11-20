import type { Page } from "@playwright/test";

// All records below are explicitly labeled browser fixtures. They never enter
// a backend or any production component's default state.
export const workspace = "00000000-0000-0000-0000-000000000001";
export const otherWorkspace = "00000000-0000-0000-0000-000000000002";
export const id = (n: number) => `00000000-0000-4000-8000-${String(n).padStart(12, "0")}`;
const collections = ["asset_service_links", "monitoring_templates", "inventory_candidates", "assets", "services", "alerts", "incidents", "problems", "maintenance", "runbooks", "handovers", "connectors", "notifications", "policies", "oncall_schedules", "notification_routes"];
export async function commandUXFixture(page: Page, role = "lead") {
  const now = new Date().toISOString(), old = new Date(Date.now() - 600_000).toISOString();
  const empty = { name: "", priority: "", owner: "", service: "", last_seen: "", ack_deadline_at: "", delivery_state: "", ack_state: "", recipient_name: "", routing: "", next_update_at: "", commander_name: "" };
  const alerts = Array.from({ length: 12 }, (_, n) => ({ ...empty, id: id(n + 1), kind: "alerts", version: 2, summary: n === 0 ? "Fixture: core uplink unavailable" : `Fixture: infrastructure fault ${n + 1}`, asset_id: id(50), asset_name: "Fixture edge router", site: "Tripoli", service: "Payments", state: "firing", severity: n < 2 ? "critical" : n < 5 ? "major" : "warning", owner: n < 3 ? "" : "Duty engineer", acknowledged: n > 4, detected_at: old, observed_at: now, created_at: old, updated_at: now, evidence_status: "recorded", origin: "external", queue_order: { deadline_status: "overdue", ack_deadline_at: old }, timeline: [] }));
  const incident = { ...alerts[0], id: id(30), kind: "incidents", summary: "Fixture: payments response", state: "investigating", priority: "P1", owner: "Duty lead", commander_name: "Duty lead", next_update_at: now };
  const connector = { id: id(60), version: 3, name: "Fixture Linux host", kind: "telegraf", site: "Tripoli", state: "connected", collector_config: { template: "host_linux", asset_id: id(50), definition_hash: "fixture-hash", revision: 3 } };
  const group = (items: unknown[] = [], total = items.length) => ({ total, items: items.slice(0, 8), limit: 8, more_available: total > Math.min(items.length, 8) });
  const summary = { workspace_id: workspace, workspace_state: "active", as_of: now, site_scope: ["Tripoli"], recent_window_seconds: 900, impact_model: "recorded_service_context_only", measurement_note: "Declared browser fixture", groups: { priority_alerts: group(alerts), unacknowledged: group(alerts.filter(a => !a.acknowledged)), critical_unacknowledged: group(alerts.filter(a => a.severity === "critical")), unowned: group(alerts.filter(a => !a.owner)), active_incidents: group([incident]), major_incidents: group([incident]), monitoring_failures: group(), overdue_acknowledgements: group(), failed_pages: group(), stale_collectors: group([{ ...alerts[0], id: id(61), kind: "connectors", summary: "Fixture stale collector", last_seen: old }]), service_health: group(), recent_changes: group([incident]) }, estate: { status: "available", limit: 2000, definition: "Declared browser fixture; verified availability and check completeness", asset_total: 4, service_total: 1, health: { healthy: 1, degraded: 0, critical: 0, unknown: 2, unavailable: 1 }, coverage: { profiled_assets: 2, unprofiled_assets: 2, covered_assets: 1, expected_checks: 4, current_checks: 2, states: { current: 2, never_observed: 2 } }, collectors: { total: 3, connected: 1, disconnected: 0, stale: 1, unseen: 1, unverified: 0, disabled: 0 }, types: { Router: 1, Server: 3 }, assets: [{ id: id(50), kind: "assets", name: "Fixture edge router", owner: "Network duty", site: "Tripoli", state: "unavailable", last_seen: now, type: "Router", freshness: "current", coverage_state: "covered" }], services: [{ id: id(70), kind: "services", name: "Fixture payments", owner: "Service owner", site: "Tripoli", state: "unknown", last_seen: "" }] } };
  const state = { summary, alerts, snapshotRows: {} as Record<string, unknown[]>, snapshotCounts: {} as Record<string, number>, queries: [] as URL[], snapshotReads: 0, summaryReads: 0, queueError: false, queueEmpty: false, summaryError: false, telemetryStale: false, telemetryError: false, telemetryForeign: false, releaseQueue: null as Promise<void> | null, releaseSummary: null as Promise<void> | null };
  await page.addInitScript(() => {
    localStorage.setItem("aether-atlas:theme", "dark");
    const browser = window as any; browser.commandUXStreams = [];
    window.EventSource = class {
      readyState = 1; onerror: (() => void) | null = null; listeners = new Map<string, EventListener[]>();
      constructor(public url: string) { browser.commandUXStreams.push(this); queueMicrotask(() => this.emit("ready")); }
      addEventListener(name: string, f: EventListener) { this.listeners.set(name, [...(this.listeners.get(name) || []), f]); }
      emit(name: string) { for (const f of this.listeners.get(name) || []) f(new Event(name)); }
      close() { this.readyState = 2; }
    } as any;
  });
  await page.route("**/api/v1/**", async route => {
    const url = new URL(route.request().url()), path = url.pathname;
    const ws = path.split("/")[4], foreign = ws === otherWorkspace;
    if (path.endsWith("/auth/config")) return route.fulfill({ json: { mode: "local", development: true, training_data: true, version: "browser-fixture" } });
    if (path.endsWith("/me")) return route.fulfill({ json: { id: id(99), name: "Fixture operator", csrf_token: "fixture-only", workspaces: [workspace, otherWorkspace].map((id, n) => ({ id, name: n ? "Fixture workspace B" : "Fixture operational workspace", state: "active", role, sites: ["Tripoli"] })) } });
    if (path.endsWith("/snapshot")) return route.fulfill({ json: { workspace_id: ws, workspace_state: "active", workspace_version: 1, cursor: `fixture:${++state.snapshotReads}`, server_time: now, training_data: true, counts: { ...Object.fromEntries(collections.map(k => [k, k === "alerts" && !foreign ? 12 : 0])), active_alerts: foreign ? 0 : 12, open_incidents: foreign ? 0 : 1, ...(foreign ? {} : state.snapshotCounts) }, ...Object.fromEntries(collections.map(k => [k, foreign ? [] : state.snapshotRows[k] ?? []])) } });
    if (path.endsWith("/command-center")) {
      state.summaryReads++; if (state.releaseSummary) await state.releaseSummary;
      if (state.summaryError) return route.fulfill({ status: 403, json: { message: "Fixture: summary access revoked" } });
      return route.fulfill({ json: foreign ? { ...summary, workspace_id: ws, groups: Object.fromEntries(Object.keys(summary.groups).map(k => [k, group()])), estate: undefined } : state.summary });
    }
    if (path.endsWith("/alerts")) {
      state.queries.push(url); if (state.releaseQueue) await state.releaseQueue;
      if (state.queueError) return route.fulfill({ status: 503, json: { message: "Fixture: queue gateway unavailable" } });
      const params = url.searchParams;
      let items = foreign || state.queueEmpty ? [] : state.alerts.filter(a => (!params.get("q") || a.summary.toLowerCase().includes(params.get("q")!.toLowerCase())) && (!params.get("severity") || a.severity === params.get("severity")) && (!params.get("status") || a.state === params.get("status")) && (params.get("acknowledged") !== "false" || !a.acknowledged));
      const offset = params.get("cursor") ? 6 : 0; const next = items.length > offset + 6;
      return route.fulfill({ json: { items: items.slice(offset, offset + 6), next_cursor: next ? "q1.fixture_page2" : "" } });
    }
    if (path.endsWith(`/alerts/${alerts[0].id}`)) return route.fulfill({ json: alerts[0] });
    if (path.endsWith("/connectors")) return route.fulfill({ json: { items: foreign ? [] : [connector], next_cursor: "" } });
    if (path.endsWith("/telemetry")) {
      if (state.telemetryError) return route.fulfill({ status: 503, json: { message: "Fixture: metrics store unavailable" } });
      const end = new Date().toISOString(), start = new Date(Date.parse(end) - 900_000).toISOString(), metric = url.searchParams.get("metric")!;
      return route.fulfill({ json: { connector_id: connector.id, asset_id: id(50), definition_hash: "fixture-hash", revision: 3, as_of: end, heartbeat_status: "current", last_seen: end, last_sample_at: state.telemetryStale ? old : end, last_sample_count: 3, max_age_seconds: 120, store_configured: true, sample_freshness: { status: state.telemetryStale ? "stale" : "current", age_seconds: state.telemetryStale ? 600 : 0, freshness_budget_seconds: 120, ingress_max_sample_age_seconds: 86400, local_backlog_age_status: "unverified" }, series: { status: "success", data: { resultType: "matrix", result: [{ metric: { __name__: metric, workspace_id: state.telemetryForeign ? otherWorkspace : workspace, connector_id: connector.id, asset_id: id(50), site: "Tripoli", ...(metric.includes("cpu") ? { cpu: "cpu-total" } : metric.includes("disk") ? { path: "/" } : {}) }, values: [[Date.parse(end) / 1000, metric.includes("cpu") ? "80" : metric.includes("mem") ? "64" : "85"]] }] } }, query: { metric, start, end, step_seconds: 15, max_points_per_series: 61, max_series: 256 }, unit: "percent", unit_status: "template_field_contract" } });
    }
    if (path.endsWith("/response")) return route.fulfill({ status: 403, json: { message: "Fixture response mutations excluded; covered by existing response regressions" } });
    return route.fulfill({ json: { items: [], next_cursor: "" } });
  });
  return state;
}
