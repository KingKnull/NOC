// Labeled, deterministic test data. Never imported by the served application.
import { commandGroups } from "../../src-svelte/command-center";
export const fixtureTime = "2026-12-02T00:00:00Z";
export function commandRecord(id: string, kind = "alerts", changes: Record<string, unknown> = {}) {
  return { id, kind, version: 2, summary: `Fixture ${kind} ${id}`, name: "", site: "Fixture site", state: kind === "alerts" ? "firing" : "unknown", severity: "critical", priority: "", owner: "Fixture owner", service: "Fixture recorded service", created_at: fixtureTime, updated_at: fixtureTime, observed_at: fixtureTime, last_seen: fixtureTime, acknowledged: false, ack_deadline_at: "", delivery_state: "", ack_state: "", recipient_name: "", routing: "", next_update_at: "", commander_name: "", evidence_status: "recorded", ...changes };
}
export function commandFixture(workspace = "core", populated = false): any {
  const groups = Object.fromEntries(Object.keys(commandGroups).map(key => [key, { total: 0, items: [], limit: 8, more_available: false }]));
  const estate = { status: "available", limit: 2000, asset_total: 0, service_total: 0, health: { healthy: 0, degraded: 0, critical: 0, unavailable: 0, unknown: 0 },
    coverage: { profiled_assets: 0, unprofiled_assets: 0, covered_assets: 0, expected_checks: 0, current_checks: 0, states: {} },
    collectors: { total: 0, connected: 0, disconnected: 0, stale: 0, unseen: 0, unverified: 0, disabled: 0 }, types: {}, assets: [] as any[], services: [] as any[],
    definition: "Fixture contract: current event-fed availability uses 300s and collector binding. Healthy requires current approved periodic checks. Coverage and collector state are not ingestion or service availability." };
  if (populated) {
    const alerts = Array.from({ length: 8 }, (_, index) => commandRecord(`alert-${index}`, "alerts", { owner: index ? "Fixture owner" : "", observed_at: index ? fixtureTime : "2026-12-02T00:02:00Z", evidence_status: index ? "recorded" : "future_clock" }));
    const incident = commandRecord("incident", "incidents", { priority: "P1", state: "investigating", commander_name: "Fixture commander", next_update_at: "2026-12-02T00:10:00Z" });
    const notification = commandRecord("page", "notifications", { state: "retry", delivery_state: "ambiguous", ack_state: "pending", ack_deadline_at: "2026-12-01T23:59:00Z" });
    const fill = (key: string, items: any[], total = items.length) => groups[key] = { total, items, limit: 8, more_available: total > items.length };
    fill("priority_alerts", alerts, 252); fill("unacknowledged", alerts, 252); fill("critical_unacknowledged", alerts.slice(0, 2));
    fill("active_incidents", [incident]); fill("major_incidents", [incident]); fill("overdue_acknowledgements", [notification]); fill("failed_pages", [notification]);
    fill("unowned", [alerts[0]]); fill("monitoring_failures", [alerts[1]]); fill("stale_collectors", [commandRecord("collector", "connectors", { state: "connected", last_seen: "2026-12-01T23:00:00Z" })]);
    fill("service_health", [commandRecord("service", "services", { state: "unknown" })]); fill("recent_changes", [alerts[0], incident]);
    estate.asset_total = 5; estate.service_total = 1; estate.health = { healthy: 1, degraded: 0, critical: 1, unavailable: 1, unknown: 2 };
    estate.coverage = { profiled_assets: 4, unprofiled_assets: 1, covered_assets: 1, expected_checks: 4, current_checks: 1, states: {} };
    estate.collectors = { total: 3, connected: 1, disconnected: 1, stale: 1, unseen: 0, unverified: 0, disabled: 0 }; estate.types = { server: 5 } as any;
    estate.assets = ["critical", "unavailable", "unknown", "unknown", "healthy"].map((state, index) => ({ id: `asset-${index}`, kind: "assets", name: `Fixture asset ${index}`, type: "server", site: "Fixture site", owner: "Fixture owner", service: "Fixture recorded service", state, observed_state: state === "unknown" ? "healthy" : state, last_seen: state === "unknown" ? "2026-12-01T22:00:00Z" : fixtureTime, freshness: state === "unknown" ? "stale" : "current", coverage_state: state === "healthy" ? "covered" : "missing" }));
    estate.services = [{ id: "service", kind: "services", name: "Fixture recorded service", site: "", owner: "Fixture owner", state: "healthy", last_seen: fixtureTime, updated_at: fixtureTime }];
  }
  return { workspace_id: workspace, workspace_state: "active", as_of: fixtureTime, site_scope: null, recent_window_seconds: 900, impact_model: "recorded_service_context_only", measurement_note: "Fixture permitted records. Recorded service context is not proven blast radius. Latest alert/incident updates are not a complete change ledger.", groups, estate };
}
