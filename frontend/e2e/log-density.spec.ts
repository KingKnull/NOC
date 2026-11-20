import { expect, test, type Page } from "@playwright/test";
import { accountAction } from "./account-actions";
import AxeBuilder from "@axe-core/playwright";
import { mkdirSync, writeFileSync } from "node:fs";

// Deliberately labeled fixtures exercise a complete100-row operational page.
const workspace = "00000000-0000-0000-0000-000000000001";
const collections = ["asset_service_links", "monitoring_templates", "inventory_candidates", "assets", "services", "alerts", "incidents", "problems", "maintenance", "runbooks", "handovers", "connectors", "notifications", "policies", "oncall_schedules", "notification_routes"];
const events = Array.from({ length: 100 }, (_, index) => ({ schema_version: 1, event_id: `00000000-0000-0000-0000-${String(index + 100).padStart(12, "0")}`, timestamp: "2026-11-17T00:00:00Z", received_timestamp: "2026-11-17T00:00:01Z", hostname: "density-fixture-host", source_id: "fixture-source", source_name: "Density browser fixture", severity: "warning", site: "Fixture site", message: `Fixture event ${index + 1}\n` + "Complete message content retained for authorized event investigation. ".repeat(80) + `\nEND OF FIXTURE EVENT ${index + 1}`, structured_fields: {}, ingestion_metadata: {} }));

async function installation(page: Page) {
  await page.route("**/api/v1/**", route => {
    const path = new URL(route.request().url()).pathname;
    if (path.endsWith("/auth/config")) return route.fulfill({ json: { mode: "local", development: true, training_data: false, version: "fixture", login_url: "/auth/login" } });
    if (path.endsWith("/me")) return route.fulfill({ json: { id: "00000000-0000-0000-0000-000000000010", name: "Density fixture operator", username: "fixture@local", csrf_token: "fixture-only", workspaces: [{ id: workspace, name: "Density browser fixture", role: "lead", sites: null, state: "active" }] } });
    if (path.endsWith("/snapshot")) return route.fulfill({ json: { workspace_id: workspace, workspace_name: "Density browser fixture", workspace_state: "active", workspace_version: 1, cursor: "00000000-0000-0000-0000-000000000020", server_time: "2026-11-17T00:00:00Z", training_data: false, counts: Object.fromEntries(collections.map(kind => [kind, 0])), ...Object.fromEntries(collections.map(kind => [kind, []])) } });
    if (path.endsWith("/stream")) return route.fulfill({ contentType: "text/event-stream", body: "event: ready\ndata: {}\n\n" });
    if (path.endsWith("/logs/analytics/overview")) return route.fulfill({ json: { total_events: 100, events_per_second: 100 / 3600, critical_events: 0, warning_events: 100, sources: [{ value: "Density browser fixture", count: 100 }], hosts: [{ value: "density-fixture-host", count: 100 }], severities: [{ value: "warning", count: 100 }], timeline: [{ timestamp: events[0].timestamp, count: 100 }], categories: [], applications: [], complete: true, as_of: events[0].received_timestamp, source_status: { active_sources: 1, ingestion_failures: 0, parsing_failures: 0, complete: true } } });
    if (path.endsWith("/logs/health")) return route.fulfill({ json: { storage: { available: true, backend: "explicit-browser-fixture" }, search_indexing: "asynchronous" } });
    if (path.endsWith("/logs/search")) return route.fulfill({ json: { events, count: 100, count_exact: true, complete: true, as_of: events[0].received_timestamp, duration_ms: 5 } });
    const selected = events.find(event => path.endsWith(`/logs/events/${event.event_id}`));
    if (selected) return route.fulfill({ json: selected });
    return route.fulfill({ json: { items: [], next_cursor: "" } });
  });
  await page.goto(`/?workspace=${workspace}&view=logs`);
  await expect(page.locator(".log-events-table tbody tr")).toHaveCount(100);
  await page.getByLabel("Auto refresh · 10 seconds").uncheck();
}

for (const theme of ["dark", "light"]) for (const scale of [1, 2]) for (const [width, height] of [[1366, 768], [390, 844]]) {
  test(`log density ${theme} ${width} ${scale * 100}% retains readable keyboard endpoints`, async ({ page }, testInfo) => {
    test.setTimeout(90_000); // 100-row scrolling, full-message review and axe instrumentation.
    await page.setViewportSize({ width, height });
    await page.addInitScript(({ theme, scale }) => {
      localStorage.setItem("aether-atlas:theme", theme);
      document.addEventListener("DOMContentLoaded", () => { document.documentElement.style.fontSize = `${16 * scale}px`; });
    }, { theme, scale });
    await installation(page);
    const region = page.getByRole("region", { name: "Log event results · scroll to view all columns", exact: true });
    const geometry = await region.evaluate(node => ({ height: node.clientHeight, scrollHeight: node.scrollHeight, viewport: innerHeight, documentWidth: document.documentElement.scrollWidth, viewportWidth: innerWidth }));
    await testInfo.attach("geometry.json", { body: JSON.stringify(geometry), contentType: "application/json" });
    const evidenceDir = process.env.NOC_LOG_DENSITY_ARTIFACTS;
    const evidenceName = `${theme}-${width}-${scale * 100}`;
    if (evidenceDir) {
      mkdirSync(evidenceDir, { recursive: true });
      writeFileSync(`${evidenceDir}/${evidenceName}.json`, JSON.stringify(geometry, null, 2));
    }
    expect(geometry.height).toBeLessThanOrEqual(height * .65 + 2);
    expect(geometry.scrollHeight).toBeGreaterThan(geometry.height);
    expect(geometry.documentWidth).toBeLessThanOrEqual(geometry.viewportWidth + 1);
    await region.focus();
    await region.press("End");
    await expect.poll(() => region.evaluate(node => node.scrollHeight - node.clientHeight - node.scrollTop)).toBeLessThanOrEqual(2);
    const header = region.getByRole("columnheader").last();
    const sticky = await header.evaluate(node => ({ position: getComputedStyle(node).position, top: node.getBoundingClientRect().top, region: node.closest(".log-table-scroll")!.getBoundingClientRect().top }));
    expect(sticky.position).toBe("sticky");
    expect(Math.abs(sticky.top - sticky.region)).toBeLessThanOrEqual(2);
    await region.press("Home");
    await expect.poll(() => region.evaluate(node => node.scrollTop)).toBe(0);
    await region.press("End");
    await expect.poll(() => region.evaluate(node => node.scrollHeight - node.clientHeight - node.scrollTop)).toBeLessThanOrEqual(2);
    const opener = region.getByRole("button", { name: `Open event ${events.at(-1)!.event_id}`, exact: true });
    await opener.focus();
    const visible = await opener.evaluate(node => { const target = node.getBoundingClientRect(), region = node.closest(".log-table-scroll")!.getBoundingClientRect(), header = node.closest("table")!.querySelector("thead th:last-child")!.getBoundingClientRect(); return { top: target.top, bottom: target.bottom, header: header.bottom, regionTop: region.top, regionBottom: region.bottom, visible: target.top >= header.bottom - 1 && target.bottom <= region.bottom + 1 }; });
    await expect.poll(() => opener.evaluate(node => {
      const target = node.getBoundingClientRect(), region = node.closest(".log-table-scroll")!.getBoundingClientRect(), header = node.closest("table")!.querySelector("thead th:last-child")!.getBoundingClientRect();
      return target.top >= header.bottom - 1 && target.bottom <= region.bottom + 1;
    }), JSON.stringify(visible)).toBe(true);
    await opener.press("Enter");
    await expect(page.locator(".log-event-message")).toHaveText(events.at(-1)!.message);
    for (const label of ["View surrounding events · ±5s", "Track session / PID"]) {
      const action = page.getByRole("button", { name: label, exact: true });
      const shape = await action.evaluate(node => {
        const bounds = node.getBoundingClientRect(), drawer = node.closest(".log-event-drawer")!.getBoundingClientRect();
        return { contained: bounds.left >= drawer.left - 1 && bounds.right <= drawer.right + 1, fullLabel: node.scrollWidth <= node.clientWidth + 1 };
      });
      expect(shape, label).toEqual({ contained: true, fullLabel: true });
    }
    const message = page.getByRole("region", { name: "Full log event message · scroll to read", exact: true });
    await message.focus();
    await expect(message).toBeFocused();
    await message.press("End");
    await expect.poll(() => message.evaluate(node => node.scrollHeight - node.clientHeight - node.scrollTop)).toBeLessThanOrEqual(2);
    const accessibility = await new AxeBuilder({ page }).include(".log-event-drawer").analyze();
    expect(accessibility.violations).toEqual([]);
    const close = page.getByRole("button", { name: "Close event detail", exact: true });
    await close.focus();
    await close.press("Escape");
    await expect(opener).toBeFocused();
    await expect(page.locator(".log-events-table tbody tr")).toHaveCount(100);
    const screenshot = await page.screenshot();
    await testInfo.attach("keyboard-endpoint.png", { body: screenshot, contentType: "image/png" });
    if (evidenceDir) writeFileSync(`${evidenceDir}/${evidenceName}.png`, screenshot);
  });
}

// Density reduces panel chrome, not the touch target or the returned evidence.
test.describe("compact log chrome", () => {
  test.use({ hasTouch: true });
  test("account density reduces workbench padding and keeps coarse controls usable", async ({ page }) => {
    await installation(page);
    const workbench = page.locator(".log-query-workbench");
    const padding = () => workbench.evaluate(el => parseFloat(getComputedStyle(el).paddingTop));
    const comfortable = await padding();
    await accountAction(page, /Switch table density/);
    expect(await padding()).toBeLessThan(comfortable);
    const button = workbench.locator("button:visible").first();
    expect((await button.boundingBox())!.height).toBeGreaterThanOrEqual(44);
    await expect(page.locator(".log-events-table tbody tr")).toHaveCount(100);
  });
});
