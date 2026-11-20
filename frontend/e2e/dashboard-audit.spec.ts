import { accountAction } from "./account-actions";
import { writeFileSync, mkdirSync } from "node:fs";
import { test, expect, type Page } from "@playwright/test";
import AxeBuilder from "@axe-core/playwright";
import { navigation } from "../src/navigation";

const workspace = "00000000-0000-0000-0000-000000000001";
const actor = "00000000-0000-0000-0000-000000000010";
const record = "00000000-0000-0000-0000-000000000101";
const artifactDir = process.env.NOC_DASHBOARD_AUDIT_DIR || "../artifacts/dashboard-audit";
const collections = ["asset_service_links", "monitoring_templates", "inventory_candidates", "assets", "services", "alerts", "incidents", "problems", "maintenance", "runbooks", "handovers", "connectors", "notifications", "policies", "oncall_schedules", "notification_routes"];

export async function dashboardFixture(page: Page) {
  await page.addInitScript(() => localStorage.setItem("aether-atlas:theme", "dark"));
  const now = new Date().toISOString();
  const row = { id: record, kind: "alerts", version: 1, summary: "Fixture: distribution uplink requires an owner", name: "", site: "Tripoli", state: "firing", severity: "critical", priority: "", owner: "", service: "", created_at: now, updated_at: now, observed_at: "", last_seen: "", acknowledged: false, ack_deadline_at: "", delivery_state: "", ack_state: "", recipient_name: "", routing: "", evidence_status: "not_observed", next_update_at: "", commander_name: "" };
  const group = (items: unknown[] = [], total = items.length) => ({ total, items, limit: 8, more_available: total > items.length });
  const summary = { workspace_id: workspace, workspace_state: "active", as_of: now, site_scope: ["Tripoli"], recent_window_seconds: 900, impact_model: "recorded_service_context_only", measurement_note: "Browser fixture: recorded context does not prove impact.", groups: {
    priority_alerts: group([row], 1201), unacknowledged: group([row], 1201), unowned: group([row], 1201), overdue_acknowledgements: group(), failed_pages: group(), stale_collectors: group(), major_incidents: group(), service_health: group(), recent_changes: group(),
  } };
  const snapshot = { workspace_id: workspace, workspace_name: "Dashboard audit fixture", workspace_state: "active", workspace_version: 1, cursor: "fixture:1", server_time: now, training_data: true, counts: Object.fromEntries(collections.map(kind => [kind, kind === "assets" ? 1500 : kind === "services" ? 250 : 0])), ...Object.fromEntries(collections.map(kind => [kind, []])) };
  const calls: string[] = [];
  await page.route("**/api/v1/**", route => {
    const url = new URL(route.request().url());
    calls.push(url.pathname);
    if (url.pathname.endsWith("/auth/config")) return route.fulfill({ json: { mode: "local", development: true, training_data: true, version: "0.1.0" } });
    if (url.pathname.endsWith("/me")) return route.fulfill({ json: { id: actor, username: "fixture", name: "Fixture reviewer", csrf_token: "fixture", workspaces: [{ id: workspace, name: "Dashboard audit fixture", role: "lead", sites: ["Tripoli"], state: "active" }] } });
    if (url.pathname.endsWith("/snapshot")) return route.fulfill({ json: snapshot });
    if (url.pathname.endsWith("/stream")) return route.fulfill({ contentType: "text/event-stream", body: "event: ready\ndata: {}\n\n" });
    if (url.pathname.endsWith("/command-center")) return route.fulfill({ json: summary });
    if (url.pathname.endsWith("/platform/health")) return route.fulfill({ json: {} });
    if (url.pathname.endsWith("/lifecycle")) return route.fulfill({ json: { id: workspace, name: "Dashboard audit fixture", state: "active", version: 1, state_reason: "Fixture", updated_at: now } });
    if (url.pathname.endsWith("/sentinel")) return route.fulfill({ json: { enabled: false, agents: [], enrollments: [], configurations: [] } });
    if (collections.some(kind => url.pathname.endsWith(`/${kind}`))) return route.fulfill({ json: { items: [], next_cursor: "" } });
    return route.fulfill({ status: 403, json: { message: "Fixture: this data source is unavailable to this reviewer." } });
  });
  return { calls, summary, snapshot };
}

for (const destination of navigation) {
  test(`audit ${destination.label}: desktop and mobile empty/unavailable states`, async ({ page }) => {
    const errors: string[] = [];
    page.on("pageerror", error => errors.push(error.message));
    await dashboardFixture(page);
    await page.setViewportSize({ width: 1440, height: 1000 });
    await page.goto(`/?workspace=${workspace}&view=${destination.id}`);
    // Retention requires a whole-workspace admin/auditor; this fixture is scoped.
    if (destination.id === "retention") {
      await expect(page.locator("h1")).toContainText("Command center");
      return;
    }
    await expect(page.locator("h1")).toContainText(destination.label);
    await expect(page.getByLabel("Loading operational state")).toHaveCount(0);
    await page.evaluate(() => document.fonts.ready);
    await page.screenshot({ path: `${artifactDir}/screens/${destination.id}-desktop.png`, fullPage: true });
    await page.setViewportSize({ width: 390, height: 844 });
    await expect.poll(() => page.locator(".sidebar").evaluate(node => node.getBoundingClientRect().right)).toBeLessThanOrEqual(0);
    await page.screenshot({ path: `${artifactDir}/screens/${destination.id}-mobile.png`, fullPage: true });
    const reflow = await page.evaluate(() => ({ width: innerWidth, content: document.documentElement.scrollWidth, outside: [...document.querySelectorAll("main *")].filter(node => node.getBoundingClientRect().right > innerWidth + 1).slice(0, 8).map(node => ({ tag: node.tagName, class: node.className, right: node.getBoundingClientRect().right })) }));
    expect(reflow.content, JSON.stringify(reflow)).toBeLessThanOrEqual(reflow.width + 1);
    const accessibility = await new AxeBuilder({ page }).analyze();
    expect(accessibility.violations.filter(v => ["critical", "serious"].includes(v.impact || ""))).toEqual([]);
    expect(errors).toEqual([]);
  });
}

test("directory links use full scoped counts, preserve history and open the wallboard", async ({ page }) => {
  const { calls } = await dashboardFixture(page);
  await page.goto(`/?workspace=${workspace}&view=dashboards`);
  await expect(page.getByRole("region", { name: "Dashboard directory", exact: true })).toBeVisible();
  await page.locator(".dashboard-card").filter({ hasText: "Which services need review?" }).click();
  await expect(page).toHaveURL(/view=service_dashboard/);
  await expect(page.locator(".dashboard-metric").filter({ hasText: "Registered services" })).toContainText("250");
  await expect(page.locator(".dashboard-metric").filter({ hasText: "Registered assets" })).toContainText("1,500");
  await expect(page.getByRole("region", { name: "Faults for impact assessment" })).toContainText("Showing 1 of 1,201 matching records");
  expect(calls.some(path => /\/(service_dashboard|dashboards)$/.test(path))).toBe(false);
  await page.goBack();
  await expect(page).toHaveURL(/view=dashboards/);
  await page.getByRole("button", { name: "Open operations wallboard", exact: true }).last().click();
  await expect(page.getByRole("dialog", { name: "Operations wallboard" })).toBeVisible();
  await page.keyboard.press("Escape");
  await expect(page.getByRole("dialog")).toHaveCount(0);
  await expect(page.getByRole("button", { name: "Open operations wallboard", exact: true }).last()).toBeFocused();
});

test("foreign summaries and failed refreshes clear dashboard records while the directory remains usable", async ({ page }) => {
  const { summary } = await dashboardFixture(page);
  let result: unknown = summary;
  await page.route("**/command-center", route => result ? route.fulfill({ json: result }) : route.fulfill({ status: 403, json: { message: "Access revoked" } }));
  await page.goto(`/?workspace=${workspace}&view=response_dashboard`);
  await expect(page.locator(".dashboard-records")).toContainText("Fixture: distribution uplink");
  result = { ...summary, workspace_id: "foreign-workspace" };
  await page.getByRole("button", { name: "Refresh", exact: true }).click();
  // Snapshot cursor need not change for an operator-triggered refresh.
  await expect(page.getByRole("heading", { name: "Dashboard evidence unavailable" })).toBeVisible();
  await expect(page.locator(".dashboard-records")).toHaveCount(0);
  result = null;
  await page.goto(`/?workspace=${workspace}&view=dashboards`);
  await expect(page.getByRole("heading", { name: "Dashboard evidence unavailable" })).toBeVisible();
  await expect(page.locator(".dashboard-card")).toHaveCount(11);
});

test("missing attention stays unknown and a future clock is explicit", async ({ page }) => {
  const { summary } = await dashboardFixture(page);
  await page.route("**/command-center", route => route.fulfill({ json: { ...summary, groups: {}, as_of: new Date(Date.now() + 120_000).toISOString() } }));
  await page.goto(`/?workspace=${workspace}&view=response_dashboard`);
  await expect(page.getByText("Snapshot clock needs validation", { exact: true })).toBeVisible();
  await expect(page.locator(".dashboard-metric").first()).toContainText("Unavailable count");
  await expect(page.getByText("No matching records in your permitted scope.", { exact: false })).toHaveCount(0);
});

test("dashboard reflow, light theme and keyboard actions stay accessible at 320px", async ({ page }) => {
  await dashboardFixture(page);
  await page.setViewportSize({ width: 320, height: 900 });
  await page.goto(`/?workspace=${workspace}&view=dashboards`);
  await expect(page.locator(".dashboard-card")).toHaveCount(11);
  await accountAction(page, /Switch theme/);
  await expect(page.locator(".app-shell")).toHaveAttribute("dir", "ltr");
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth + 1)).toBe(true);
  const link = page.locator(".dashboard-card").filter({ hasText: "Where are signals missing?" });
  await link.focus(); await link.press("Enter");
  await expect(page).toHaveURL(/view=collection_dashboard/);
  const a11y = await new AxeBuilder({ page }).analyze();
  expect(a11y.violations).toEqual([]);
  await page.screenshot({ path: `${artifactDir}/screens/collection-light-ltr-320.png`, fullPage: true });
});

// Operational typography acceptance uses the same declared browser fixture.
const typeDir = "../artifacts/typography-20261116";
const typeBaseline = process.env.NOC_TYPE_BASELINE === "1";
const typeScreens = new Set(["overview", "dashboards", "assets", "alerts", "logs", "infrastructure"]);
for (const destination of navigation.filter(d => !typeBaseline || typeScreens.has(d.id))) {
  test(`typography ${destination.label}: operational displays and themes`, async ({ page }) => {
    test.setTimeout(90_000);
    const errors: string[] = [], failedFonts: string[] = [];
    page.on("pageerror", error => errors.push(error.message));
    page.on("response", response => { if (response.url().includes("/fonts/") && !response.ok() && response.status() !== 304) failedFonts.push(response.url()); });
    await page.addInitScript(() => {
      localStorage.setItem("aether-atlas:theme", "dark");
      const w = window as Window & { typographyCLS: number };
      w.typographyCLS = 0;
      new PerformanceObserver(list => list.getEntries().forEach(entry => {
        const shift = entry as PerformanceEntry & { hadRecentInput: boolean; value: number };
        if (!shift.hadRecentInput) w.typographyCLS += shift.value;
      })).observe({ type: "layout-shift", buffered: true });
    });
    const observations: unknown[] = [];
    await dashboardFixture(page);
    // Whole-workspace admin also exercises the actual retention destination.
    await page.route("**/api/v1/me", route => route.fulfill({ json: { id: actor, username: "fixture", name: "Typography fixture reviewer", csrf_token: "fixture", workspaces: [{ id: workspace, name: "Typography audit fixture", role: "admin", sites: null, state: "active" }] } }));
    await page.goto(`/?workspace=${workspace}&view=${destination.id}`);
    await expect(page.locator("h1")).toContainText(destination.label);
    await expect(page.getByLabel("Loading operational state")).toHaveCount(0);
    for (const theme of ["dark", "light"]) {
      if (theme === "light") await accountAction(page, /Switch theme/);
      for (const [width, height] of [[1366, 768], [1920, 1080], [2560, 1440]]) {
        await page.setViewportSize({ width, height });
        await page.evaluate(() => document.fonts.ready);
        const geometry = await page.evaluate(() => ({ width: innerWidth, content: document.documentElement.scrollWidth }));
        expect(geometry.content).toBeLessThanOrEqual(geometry.width + 1);
        if (!typeBaseline) {
          const roles = await page.locator("h1").evaluate(el => { const s = getComputedStyle(el); return { size: s.fontSize, weight: s.fontWeight, family: s.fontFamily }; });
          expect(roles.size).toBe("24px"); expect(roles.weight).toBe("600"); expect(roles.family).toContain("Inter");
          expect(await page.evaluate(() => document.fonts.check('13px "Inter"'))).toBe(true);
          const tiny = await page.locator("main").evaluate(el => [...el.querySelectorAll("*")].filter(n => n.childNodes.length && [...n.childNodes].some(c => c.nodeType === Node.TEXT_NODE && c.textContent?.trim()) && n.getBoundingClientRect().width > 0 && parseFloat(getComputedStyle(n).fontSize) < 11).map(n => n.className));
          expect(tiny).toEqual([]);
        }
        observations.push(await page.evaluate(() => ({
          theme: document.querySelector(".app-shell")?.className, width: innerWidth,
          cls: (window as Window & { typographyCLS: number }).typographyCLS,
          fontRequests: performance.getEntriesByType("resource").filter(e => e.name.includes("/fonts/")).map(e => e.name.split("/").at(-1)),
          headings: [...document.querySelectorAll("main h1, main h2, main h3")].map(el => ({ text: el.textContent, size: getComputedStyle(el).fontSize, weight: getComputedStyle(el).fontWeight })),
        })));
        if (typeScreens.has(destination.id)) await page.screenshot({ path: `${typeDir}/${typeBaseline ? "before" : "after"}/${destination.id}-${theme}-${width}.png`, fullPage: true });
      }
      if (!typeBaseline) {
        const a11y = await new AxeBuilder({ page }).withTags(["wcag2a", "wcag2aa", "wcag21aa", "wcag22aa"]).analyze();
        expect(a11y.violations).toEqual([]);
      }
    }
    mkdirSync(`${typeDir}/measurements`, { recursive: true });
    writeFileSync(`${typeDir}/measurements/${destination.id}.json`, JSON.stringify(observations, null, 2));
    expect(errors).toEqual([]); expect(failedFonts).toEqual([]);
  });
}

test("authorized audit view distinguishes delayed and replayed sample evidence", async ({ page }) => {
  await dashboardFixture(page);
  await page.route("**/api/v1/me", route => route.fulfill({ json: {
    id: actor, username: "fixture", name: "Fixture auditor", csrf_token: "fixture",
    workspaces: [{ id: workspace, name: "Dashboard audit fixture", role: "auditor", sites: [], state: "active" }],
  } }));
  const sampledAt = "2026-11-20T10:14:12.123456789Z";
  const items = ["out_of_order", "exact_replay"].map((reason, i) => ({
    id: `00000000-0000-0000-0000-00000000010${i}`, actor: "metric-detector",
    action: "condition.evidence_rejected", resource_id: record, created_at: "2026-11-20T10:15:00Z",
    data: { reason, ...(i === 0 ? { sampled_at: sampledAt } : {}) },
  }));
  await page.route(`**/api/v1/workspaces/${workspace}/audit`, route => route.fulfill({ json: { items } }));
  await page.goto(`/?workspace=${workspace}&view=audit`);
  await expect(page.getByRole("heading", { level: 1 })).toContainText("Audit trail");
  for (const [index, item] of items.entries()) {
    const row = page.getByRole("row").filter({ hasText: item.data.reason });
    await expect(row).toContainText(`Rejection reason: ${item.data.reason}`);
    await expect(row).toContainText(`Sample time: ${index === 0 ? sampledAt : "not recorded"}`);
  }
});
