import { test, expect, type Page } from "@playwright/test";
import AxeBuilder from "@axe-core/playwright";
import { commandFixture, commandRecord, fixtureTime } from "../tests/fixtures/command-center";

async function setup(page: Page, role = "admin") {
  await page.route("**/api/v1/**", route => route.fulfill({ status: 404, json: { message: "Unconfigured fixture path" } }));
  await page.route("**/auth/**", route => route.abort());
  await page.route("**/api/v1/auth/config", route => route.fulfill({ json: { mode: "local", development: true, training_data: true, version: "fixture", login_url: "" } }));
  await page.route("**/api/v1/me", route => route.fulfill({ json: { id: "fixture-command-user", name: "Fixture command operator", username: "fixture-command", csrf_token: "fixture-csrf", workspaces: ["core", "peer"].map(id => ({ id, name: `Fixture ${id}`, role, sites: null, state: "active" })) } }));
  await page.route("**/api/v1/workspaces/*/snapshot", route => route.fulfill({ json: { workspace_id: new URL(route.request().url()).pathname.split("/")[4], workspace_state: "active", workspace_version: 1, server_time: fixtureTime, counts: { alerts: 0 } } }));
  await page.route("**/api/v1/workspaces/*/command-center", route => { expect(new URL(route.request().url()).search).toBe(""); return route.fulfill({ json: commandFixture(new URL(route.request().url()).pathname.split("/")[4], true) }); });
  await page.route("**/api/v1/workspaces/*/alerts?*", route => route.fulfill({ json: { items: [], sort: "priority", as_of: fixtureTime } }));
}
const activeMetric = (page: Page) => page.locator(".attention-metric").filter({ hasText: "Active alerts" });
const health = (page: Page) => page.locator(".estate-panel").filter({ has: page.getByRole("heading", { name: "Asset availability assessment" }) });
async function loaded(page: Page) { await expect(activeMetric(page).locator("strong")).toHaveText("252"); }
async function axe(page: Page) { const result = await new AxeBuilder({ page }).include(".app-shell").withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"]).analyze(); expect(result.violations).toEqual([]); }

test("overview consumes nested exact groups and distinguishes assessed, observed, collector and ingestion states", async ({ page }) => {
  await setup(page); await page.goto("/?view=overview"); await loaded(page);
  await expect(page.locator(".attention-record")).toHaveCount(8);
  await expect(page.locator(".attention-panel .sample-note")).toContainText("8 shown · 252 total");
  await expect(page.getByText("Observation clock is in the future", { exact: true })).toBeVisible();
  await expect(health(page).locator(".bucket-list > div").filter({ hasText: "Verified healthy" }).locator("dd")).toHaveText("1");
  await expect(health(page).locator(".bucket-list > div").filter({ hasText: "Unknown evidence" }).locator("dd")).toHaveText("2");
  await expect(page.getByRole("row").filter({ hasText: "Fixture asset 2" })).toContainText("healthy · stale");
  await expect(page.getByRole("row").filter({ hasText: "Fixture asset 2" })).toContainText("Unknown evidence");
  await expect(page.getByText(/Ingestion and host performance are not measured by this projection/)).toBeVisible();
  await expect(page.locator(".service-context")).toContainText("Recorded state is not measured service availability");
  await page.getByRole("combobox", { name: "Attention queue", exact: true }).selectOption("overdue_acknowledgements");
  await expect(page.locator(".attention-record")).toHaveCount(1); await expect(page.getByText(/Overdue at projection ·/)).toBeVisible();
  await page.getByRole("combobox", { name: "Attention queue", exact: true }).selectOption("major_incidents");
  await expect(page.getByText(/Due after projection ·/)).toBeVisible();
  await page.getByRole("button", { name: "Open owning queue", exact: true }).click(); await expect(page.locator("#page-title")).toHaveText("Incidents");
});

test("estate budget failure keeps exact attention without inventing an empty or healthy estate", async ({ page }) => {
  await setup(page); const value = commandFixture("core", true); value.estate = { status: "unavailable", limit: 2000, reason: "Fixture estate exceeds the scoped aggregate budget." };
  await page.route("**/api/v1/workspaces/core/command-center", route => route.fulfill({ json: value }));
  await page.goto("/?view=overview"); await loaded(page);
  await expect(page.getByText("Estate aggregates unavailable", { exact: true })).toBeVisible();
  await expect(page.getByText(/Attention totals above remain available/)).toBeVisible();
  await expect(health(page)).toHaveCount(0); await expect(page.locator(".attention-record")).toHaveCount(8);
});

test("failed, foreign and malformed projections stay errors until explicit successful retry", async ({ page }) => {
  await setup(page); let value: any = null;
  await page.route("**/api/v1/workspaces/core/command-center", route => value === null ? route.fulfill({ status: 503, json: { message: "Fixture command unavailable" } }) : route.fulfill({ json: value }));
  await page.goto("/?view=overview"); await expect(page.getByRole("alert")).toContainText("Fixture command unavailable");
  await expect(page.locator(".snapshot-indicator")).toHaveText("Manual snapshot");
  for (const invalid of [commandFixture("peer"), {}, { ...commandFixture(), as_of: "invalid" }]) {
    value = invalid; await page.getByRole("button", { name: "Retry projection", exact: true }).click(); await expect(page.getByRole("alert")).toContainText("Command projection unavailable");
    await expect(page.getByText("No active fault records returned", { exact: true })).toHaveCount(0);
  }
  value = commandFixture(); await page.getByRole("button", { name: "Retry projection", exact: true }).click();
  await expect(activeMetric(page).locator("strong")).toHaveText("0"); await expect(page.getByText("No active fault records returned", { exact: true })).toBeVisible();
});

test("command record opens the exact owning detail while viewer scope prevents mutation", async ({ page }) => {
  await setup(page, "viewer"); let posts = 0; page.on("request", request => { if (request.method() === "POST") posts++; });
  await page.route("**/api/v1/workspaces/core/alerts/alert-0", route => route.fulfill({ json: commandRecord("alert-0") }));
  await page.route("**/api/v1/workspaces/core/alerts/alert-0/response", route => route.fulfill({ json: { workspace_id: "core", workspace_state: "active", record_id: "alert-0", record_version: 2, as_of: fixtureTime, eligible_members: { items: [] }, groups: {} } }));
  await page.goto("/?view=overview"); await loaded(page); const trigger = page.locator(".attention-record").first(); await trigger.click();
  const drawer = page.getByRole("dialog", { name: "Record investigation" }); await expect(drawer).toContainText("Fixture alerts alert-0");
  await expect(drawer.getByRole("heading", { name: "Version-fenced response action" })).toHaveCount(0); expect(posts).toBe(0);
  await drawer.getByRole("button", { name: "Close investigation" }).click(); await expect(trigger).toBeFocused();
});

test("superseded workspace command replies are discarded", async ({ page }) => {
  await setup(page); let release!: () => void, complete!: () => void;
  const delayed = new Promise<void>(resolve => release = resolve), settled = new Promise<void>(resolve => complete = resolve);
  await page.route("**/api/v1/workspaces/core/command-center", async route => { await delayed; const value = commandFixture("core", true); value.groups.priority_alerts.items[0].summary = "Fixture old scope reply"; await route.fulfill({ json: value }).catch(() => {}); complete(); });
  const started = page.waitForRequest(request => request.url().endsWith("/core/command-center")); await page.goto("/?view=overview"); await started;
  await page.getByRole("combobox", { name: "Workspace", exact: true }).selectOption("peer"); await loaded(page);
  release(); await settled; await expect(page.getByText("Fixture old scope reply", { exact: true })).toHaveCount(0); await expect(page.locator(".page-breadcrumb")).toContainText("Fixture peer");
});

test("projection polling is bounded, pauses offline or hidden, stops after errors and cleans up", async ({ page }) => {
  await setup(page); await page.clock.install({ time: new Date(fixtureTime) }); let reads = 0, fail = false;
  await page.route("**/api/v1/workspaces/core/command-center", route => { reads++; return fail ? route.fulfill({ status: 503, json: { message: "Fixture polling failure" } }) : route.fulfill({ json: commandFixture("core", true) }); });
  await page.goto("/?view=wallboard"); await loaded(page); expect(reads).toBe(1);
  await expect(page.getByRole("combobox", { name: "Projection refresh interval", exact: true })).toHaveValue("0");
  await page.clock.fastForward(120_000); expect(reads).toBe(1);
  await page.getByRole("combobox", { name: "Projection refresh interval", exact: true }).selectOption("30"); await expect(page.getByRole("combobox", { name: "Projection refresh interval", exact: true })).toHaveValue("30"); await page.clock.fastForward(31_000); await expect.poll(() => reads).toBe(2); await loaded(page);
  await page.evaluate(() => { Object.defineProperty(navigator, "onLine", { configurable: true, get: () => false }); window.dispatchEvent(new Event("offline")); });
  await page.clock.fastForward(90_000); expect(reads).toBe(2); await expect(page.locator(".refresh-mode")).toContainText("browser offline");
  await page.evaluate(() => { Object.defineProperty(document, "hidden", { configurable: true, get: () => true }); Object.defineProperty(navigator, "onLine", { configurable: true, get: () => true }); document.dispatchEvent(new Event("visibilitychange")); window.dispatchEvent(new Event("online")); });
  await page.clock.fastForward(90_000); expect(reads).toBe(2);
  fail = true; await page.evaluate(() => { Object.defineProperty(document, "hidden", { configurable: true, get: () => false }); document.dispatchEvent(new Event("visibilitychange")); });
  await page.clock.fastForward(1500); await expect.poll(() => reads).toBe(3); await expect(page.getByRole("alert")).toContainText("Fixture polling failure");
  await page.clock.fastForward(120_000); expect(reads).toBe(3);
  fail = false; await page.getByRole("button", { name: "Retry projection", exact: true }).click(); await loaded(page); expect(reads).toBe(4);
  await page.getByRole("navigation", { name: "Primary navigation", exact: true }).getByRole("button", { name: "Alert queue", exact: true }).click();
  await expect(page.getByRole("heading", { name: "0 alert records on this server page", exact: true })).toBeVisible(); await page.clock.fastForward(120_000); expect(reads).toBe(4);
});

test("wallboard scale and fullscreen follow real browser state", async ({ page }, testInfo) => {
  await setup(page); await page.setViewportSize({ width: 1600, height: 1000 }); await page.goto("/?view=wallboard"); await loaded(page);
  await page.getByRole("combobox", { name: "Wallboard display scale", exact: true }).selectOption("large"); await expect(page.locator(".command-workspace")).toHaveClass(/large/);
  await expect(activeMetric(page).locator("strong")).toHaveCSS("font-size", "40px"); await page.getByRole("button", { name: "Enter fullscreen", exact: true }).click();
  await expect.poll(() => page.evaluate(() => !!document.fullscreenElement)).toBe(true); await expect(page.locator(".command-workspace")).toHaveClass(/fullscreen/);
  await page.screenshot({ path: testInfo.outputPath("wallboard-fullscreen-large.png") });
  await page.getByRole("button", { name: "Exit fullscreen", exact: true }).click(); await expect.poll(() => page.evaluate(() => !!document.fullscreenElement)).toBe(false);
});

test("fullscreen refusal is explicit and never reports entered fullscreen", async ({ page }) => {
  await setup(page); await page.addInitScript(() => { HTMLElement.prototype.requestFullscreen = () => Promise.reject(new DOMException("Fixture denied", "NotAllowedError")); });
  await page.goto("/?view=wallboard"); await loaded(page); await page.getByRole("button", { name: "Enter fullscreen", exact: true }).click();
  await expect(page.getByRole("alert")).toContainText("browser did not enter or leave fullscreen"); await expect(page.locator(".command-workspace")).not.toHaveClass(/fullscreen/); await expect(page.getByRole("button", { name: "Exit fullscreen", exact: true })).toHaveCount(0);
});

for (const route of ["overview", "wallboard"]) for (const [width, height] of [[1280,800],[1440,900],[1600,1000],[1920,1080]]) {
  test(`${route} populated projection fits ${width}x${height}`, async ({ page }, testInfo) => {
    await setup(page); await page.setViewportSize({ width, height }); await page.goto(`/?view=${route}`); await loaded(page); await axe(page);
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
    await page.screenshot({ path: testInfo.outputPath(`${route}-${width}x${height}.png`), fullPage: true });
    await page.locator(".estate-layout").scrollIntoViewIfNeeded();
    await page.screenshot({ path: testInfo.outputPath(`${route}-estate-${width}x${height}.png`) });
    if (route === "overview") { await page.getByRole("region", { name: "Asset evidence table", exact: true }).scrollIntoViewIfNeeded(); await page.screenshot({ path: testInfo.outputPath(`asset-evidence-${width}x${height}.png`) }); }
  });
}

test("populated mobile projection remains operable with safe text in both themes", async ({ page }, testInfo) => {
  await setup(page); const value = commandFixture("core", true); value.groups.priority_alerts.items[0].summary = '<img src=x onerror="alert(1)"> Fixture escaped title';
  await page.route("**/api/v1/workspaces/core/command-center", route => route.fulfill({ json: value }));
  await page.setViewportSize({ width: 390, height: 844 }); await page.goto("/?view=overview"); await loaded(page);
  await expect(page.locator(".attention-record").first()).toContainText('<img src=x onerror="alert(1)">'); await expect(page.locator(".attention-record img")).toHaveCount(0);
  const table = page.getByRole("region", { name: "Asset evidence table", exact: true }); await table.focus(); await expect(table).toBeFocused();
  await page.keyboard.press("ArrowRight"); await expect.poll(() => table.evaluate(element => element.scrollLeft)).toBeGreaterThan(0);
  await page.locator("main.content").evaluate(element => element.scrollTop = 0);
  for (const theme of ["dark", "light"]) {
    if (theme === "light") { await page.getByLabel("Session details", { exact: true }).click(); await page.getByRole("button", { name: "Toggle theme", exact: true }).click(); await page.keyboard.press("Escape"); }
    await axe(page); expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
    await page.screenshot({ path: testInfo.outputPath(`overview-mobile-${theme}.png`) });
  }
});
