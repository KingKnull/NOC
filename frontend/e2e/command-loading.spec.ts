import { test, expect } from "@playwright/test";
import { mkdirSync, writeFileSync } from "node:fs";

const workspace = "00000000-0000-0000-0000-000000000001";
const collections = ["asset_service_links", "monitoring_templates", "inventory_candidates", "assets", "services", "alerts", "incidents", "problems", "maintenance", "runbooks", "handovers", "connectors", "notifications", "policies", "oncall_schedules", "notification_routes"];
const evidenceDir = process.env.NOC_COMMAND_LOADING_ARTIFACTS;

for (const theme of ["dark", "light"]) for (const scale of [1, 2]) for (const [width, height] of [[1366, 768], [1920, 1080], [2560, 1440]]) {
  test(`command summary loading: ${theme}, ${width}px, ${scale * 100}% text`, async ({ page }) => {
    await page.setViewportSize({ width, height });
    await page.addInitScript(({ theme, scale }) => {
      localStorage.setItem("aether-atlas:theme", theme);
      document.addEventListener("DOMContentLoaded", () => { document.documentElement.style.fontSize = `${16 * scale}px`; });
      const state = window as Window & { commandLoadingShifts: { value: number; sources: string[] }[] };
      state.commandLoadingShifts = [];
      new PerformanceObserver(list => list.getEntries().forEach(entry => {
        const shift = entry as PerformanceEntry & { hadRecentInput: boolean; value: number; sources: { node?: Element }[] };
        if (!shift.hadRecentInput) state.commandLoadingShifts.push({ value: shift.value, sources: shift.sources.map(s => s.node?.className || s.node?.tagName || "removed") });
      })).observe({ type: "layout-shift", buffered: true });
    }, { theme, scale });
    const now = new Date().toISOString();
    const snapshot = { workspace_id: workspace, workspace_name: "Command loading browser fixture", workspace_state: "active", workspace_version: 1, cursor: "fixture:1", server_time: now, training_data: true, counts: Object.fromEntries(collections.map(c => [c, 0])), ...Object.fromEntries(collections.map(c => [c, []])) };
    const group = { total: 0, items: [], limit: 8, more_available: false };
    const summary = { workspace_id: workspace, workspace_state: "active", as_of: now, site_scope: null, recent_window_seconds: 900, impact_model: "recorded_service_context_only", measurement_note: "Browser fixture; not operational evidence", groups: Object.fromEntries(["priority_alerts", "unacknowledged", "unowned", "overdue_acknowledgements", "failed_pages", "stale_collectors", "major_incidents", "service_health", "recent_changes", "active_incidents", "critical_unacknowledged", "monitoring_failures"].map(key => [key, group])) };
    let release!: () => void;
    const pending = new Promise<void>(resolve => { release = resolve; });
    await page.route("**/api/v1/**", async route => {
      const path = new URL(route.request().url()).pathname;
      if (path.endsWith("/auth/config")) return route.fulfill({ json: { mode: "local", development: true, training_data: true, version: "fixture" } });
      if (path.endsWith("/me")) return route.fulfill({ json: { id: "fixture-actor", name: "Fixture reviewer", csrf_token: "fixture", workspaces: [{ id: workspace, name: snapshot.workspace_name, state: "active", role: "admin", sites: null }] } });
      if (path.endsWith("/snapshot")) return route.fulfill({ json: snapshot });
      if (path.endsWith("/stream")) return route.fulfill({ contentType: "text/event-stream", body: "event: ready\ndata: {}\n\n" });
      if (path.endsWith("/command-center")) { await pending; return route.fulfill({ json: summary }); }
      return route.fulfill({ json: { items: [], next_cursor: "" } });
    });
    await page.goto(`/?workspace=${workspace}&view=overview`);
    const center = page.getByRole("region", { name: "Operational command center", exact: true });
    await expect(center).toHaveAttribute("aria-busy", "true");
    await expect(center.getByRole("heading", { name: "Actionable alert queue" })).toBeVisible();
    await expect(center.locator(".command-counter strong")).toHaveText(Array(8).fill("—"));
    await expect(center).not.toContainText("No active fault records");
    await expect(center.locator(".command-signal")).toHaveCount(4);
    await page.evaluate(() => document.fonts.ready);
    // Measure the independent summary response, after initial app/font startup.
    await page.waitForTimeout(200);
    await page.evaluate(() => { (window as Window & { commandLoadingShifts: unknown[] }).commandLoadingShifts = []; });
    release();
    await expect(center).toHaveAttribute("aria-busy", "false");
    await expect(center.getByRole("heading", { name: "Actionable alert queue" })).toBeVisible();
    await expect(center.locator(".command-counter strong")).toHaveText([...Array(6).fill("—"), "0", "0"]);
    await page.waitForTimeout(250);
    const measurement = await page.evaluate(() => {
      const shifts = (window as Window & { commandLoadingShifts: { value: number; sources: string[] }[] }).commandLoadingShifts;
      return { shifts, total: shifts.reduce((sum, shift) => sum + shift.value, 0), documentWidth: document.documentElement.scrollWidth, viewportWidth: innerWidth };
    });
    expect(measurement.total, JSON.stringify(measurement)).toBeLessThan(0.1);
    expect(measurement.documentWidth).toBeLessThanOrEqual(measurement.viewportWidth + 1);
    if (evidenceDir) {
      mkdirSync(evidenceDir, { recursive: true });
      writeFileSync(`${evidenceDir}/${theme}-${width}-${scale * 100}.json`, JSON.stringify(measurement, null, 2));
    }
  });
}

test("command summary access failure clears prior records and keeps an explicit retry", async ({ page }) => {
  const now = new Date().toISOString();
  const snapshot = { workspace_id: workspace, workspace_name: "Command clearance browser fixture", workspace_state: "active", workspace_version: 1, cursor: "fixture:1", server_time: now, training_data: true, counts: Object.fromEntries(collections.map(c => [c, 0])), ...Object.fromEntries(collections.map(c => [c, []])) };
  const row = { id: "00000000-0000-0000-0000-000000000101", kind: "incidents", summary: "Fixture: previously visible fault", created_at: now, updated_at: now, state: "firing", severity: "critical", site: "", owner: "", evidence_status: "not_observed" };
  const summary = { workspace_id: workspace, workspace_state: "active", as_of: now, site_scope: null, groups: { active_incidents: { total: 1, items: [row], limit: 8, more_available: false } } };
  let permitted = true;
  await page.route("**/api/v1/**", route => {
    const path = new URL(route.request().url()).pathname;
    if (path.endsWith("/auth/config")) return route.fulfill({ json: { mode: "local", development: true, training_data: true, version: "fixture" } });
    if (path.endsWith("/me")) return route.fulfill({ json: { id: "fixture-actor", name: "Fixture reviewer", csrf_token: "fixture", workspaces: [{ id: workspace, name: snapshot.workspace_name, state: "active", role: "admin", sites: null }] } });
    if (path.endsWith("/snapshot")) return route.fulfill({ json: snapshot });
    if (path.endsWith("/stream")) return route.fulfill({ contentType: "text/event-stream", body: "event: ready\ndata: {}\n\n" });
    if (path.endsWith("/command-center")) return permitted ? route.fulfill({ json: summary }) : route.fulfill({ status: 403, json: { message: "Fixture: access revoked" } });
    return route.fulfill({ json: { items: [], next_cursor: "" } });
  });
  await page.goto(`/?workspace=${workspace}&view=overview`);
  const center = page.getByRole("region", { name: "Operational command center", exact: true });
  await expect(center).toContainText(row.summary);
  permitted = false;
  await page.getByRole("button", { name: "Refresh", exact: true }).click();
  await expect(page.getByRole("heading", { name: "Operational priorities unavailable" })).toBeVisible();
  await expect(center).not.toContainText(row.summary);
  await expect(center.locator(".command-counter strong")).toHaveText(Array(8).fill("—"));
  await expect(center).toHaveAttribute("aria-busy", "false");
  permitted = true;
  await page.getByRole("button", { name: "Retry priorities", exact: true }).click();
  await expect(center).toContainText(row.summary);
});
