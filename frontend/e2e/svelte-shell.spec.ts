import { commandFixture } from "../tests/fixtures/command-center";
import { test, expect, type Page } from "@playwright/test";
import AxeBuilder from "@axe-core/playwright";
import { routes } from "../src-svelte/routes";

const asOf = "2026-12-02T00:00:00Z";
const core = { id: "core", name: "Fixture core", role: "admin", sites: null, state: "active" };
const memberships = [core, { ...core, id: "peer", name: "Fixture peer", role: "viewer" }];
const snapshot = (id = "core", counts: Record<string, number> = { alerts: 0, incidents: 0, assets: 0, notifications: 0 }) => ({ workspace_id: id, workspace_state: "active", workspace_version: 1, server_time: asOf, counts });
async function setup(page: Page, config = { development: true, training_data: false }) {
  await page.route("**/api/v1/**", route => route.fulfill({ status: 404, json: { message: "Unconfigured fixture path" } }));
  await page.route("**/auth/**", route => route.abort());
  await page.route("**/api/v1/auth/config", route => route.fulfill({ json: { mode: "local", version: "fixture-version", login_url: "/auth/login", ...config } }));
  await page.route("**/api/v1/me", route => route.fulfill({ json: { id: "fixture-shell-operator", name: "Fixture operator", username: "fixture-login", csrf_token: "fixture-private-csrf", workspaces: memberships } }));
  await page.route("**/api/v1/workspaces/*/snapshot", route => route.fulfill({ json: snapshot(new URL(route.request().url()).pathname.split("/")[4]) }));
  await page.route("**/api/v1/workspaces/*/command-center", route => route.fulfill({ json: commandFixture(new URL(route.request().url()).pathname.split("/")[4]) }));
  await page.route("**/api/v1/workspaces/*/alerts?*", route => route.fulfill({ json: { items: [], next_cursor: "" } }));
}
async function opened(page: Page) { await expect(page.locator("#page-title")).toBeVisible(); await expect(page.locator(".snapshot-indicator")).toHaveAttribute("data-state", "manual"); }
const navigation = (page: Page) => page.getByRole("navigation", { name: "Primary navigation", exact: true });
async function axe(page: Page, include = ".app-shell") {
  const result = await new AxeBuilder({ page }).include(include).withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"]).analyze();
  expect(result.violations).toEqual([]);
}

test("shell geometry, type scale and independent scrolling use canonical dimensions", async ({ page }) => {
  await setup(page); await page.setViewportSize({ width: 1280, height: 800 }); await page.goto("/?view=overview"); await opened(page);
  expect((await page.locator(".topbar").boundingBox())?.height).toBe(56);
  expect((await page.locator(".sidebar").boundingBox())?.width).toBe(232);
  expect((await page.locator("main.content").boundingBox())?.y).toBe(56);
  await expect(page.locator("#page-title")).toHaveCSS("font-size", "24px");
  await expect(page.locator("body")).toHaveCSS("font-size", "13px");
  await page.setViewportSize({ width: 1280, height: 500 });
  const positions = await page.evaluate(() => {
    const nav = document.querySelector(".sidebar nav")!, main = document.querySelector("main.content")!;
    nav.scrollTop = 100; main.scrollTop = 100;
    return { navigation: nav.scrollTop, content: main.scrollTop, document: window.scrollY, overflow: document.documentElement.scrollWidth > innerWidth };
  });
  expect(positions.navigation).toBeGreaterThan(0); expect(positions.content).toBeGreaterThan(0); expect(positions.document).toBe(0); expect(positions.overflow).toBe(false);
});

test("all 43 canonical routes remain unique, navigable and selected within the shell", async ({ page }) => {
  await setup(page); await page.goto("/?view=overview"); await opened(page);
  expect(routes).toHaveLength(43);
  for (const route of routes) {
    const button = navigation(page).getByRole("button", { name: route.label, exact: true });
    await expect(button).toHaveCount(1); await button.click();
    await expect(page.locator("#page-title")).toHaveText(route.label);
    await expect(button).toHaveAttribute("aria-current", "page");
    await expect(page).toHaveURL(new RegExp(`view=${route.id}$`));
  }
  await page.goto("/?view=sentinel"); await expect(page.locator("#page-title")).toHaveText("Splunk forwarder");
  await expect(navigation(page).getByRole("button", { name: "Splunk forwarder", exact: true })).toHaveAttribute("aria-current", "page");
});

test("rail, closed groups and keyboard tooltips persist only validated navigation preferences", async ({ page }) => {
  await setup(page); await page.goto("/?view=overview"); await opened(page);
  await navigation(page).getByRole("button", { name: "Collapse Governance navigation", exact: true }).click();
  await expect(navigation(page).getByRole("button", { name: "Runbooks", exact: true })).toBeHidden();
  await page.getByRole("button", { name: "Collapse sidebar", exact: true }).click();
  expect((await page.locator(".sidebar").boundingBox())?.width).toBe(64);
  await navigation(page).getByRole("button", { name: "Alert queue", exact: true }).focus();
  await expect(page.getByRole("tooltip")).toHaveText("Alert queue");
  await page.keyboard.press("Enter"); await expect(page.locator("#page-title")).toHaveText("Alert queue");
  await expect(page.locator("#page-title")).toBeFocused();
  await page.reload(); await opened(page);
  await expect(page.locator(".app-shell")).toHaveClass(/rail-collapsed/);
  await expect(navigation(page).getByRole("button", { name: "Expand Governance navigation", exact: true })).toHaveAttribute("aria-expanded", "false");
  const prefs = await page.evaluate(() => JSON.parse(localStorage.getItem("aether-atlas:navigation:fixture-shell-operator")!));
  expect(prefs).toEqual({ version: 1, collapsed: true, closedGroups: ["Governance"] });
  await page.getByRole("button", { name: "Expand sidebar", exact: true }).click();
  expect((await page.locator(".sidebar").boundingBox())?.width).toBe(232);
});

test("corrupt navigation storage falls back visibly and can recover on the next save", async ({ page }) => {
  await setup(page); await page.addInitScript(() => localStorage.setItem("aether-atlas:navigation:fixture-shell-operator", "{broken"));
  await page.goto("/?view=overview"); await opened(page);
  await expect(page.getByText("Navigation preferences could not be loaded. Changes apply to this session.")).toBeVisible();
  await expect(page.getByRole("button", { name: "Collapse sidebar", exact: true })).toBeVisible();
  await page.getByRole("button", { name: "Collapse sidebar", exact: true }).click();
  await expect(page.locator(".preference-error")).toHaveCount(0);
});

test("unavailable browser storage cannot prevent bootstrap, session theme or navigation", async ({ page }) => {
  await setup(page); await page.addInitScript(() => { Storage.prototype.getItem = () => { throw new Error("Fixture blocked storage"); }; Storage.prototype.setItem = () => { throw new Error("Fixture blocked storage"); }; });
  await page.goto("/?view=overview"); await opened(page);
  await expect(page.getByText("Theme preference could not be loaded. Changes apply to this session.")).toBeVisible();
  await page.getByRole("button", { name: "Toggle theme", exact: true }).click();
  await expect(page.locator("html")).toHaveClass(/theme-light/);
  await expect(page.getByText("Theme preference could not be saved. Changes apply to this session.")).toBeVisible();
  await page.getByRole("button", { name: "Collapse sidebar", exact: true }).click();
  await expect(page.locator(".preference-error")).toHaveAttribute("title", "Navigation preferences could not be saved. Changes apply to this session.");
});

test("page finder supports shortcut, keyboard selection, empty results and safe untrusted input", async ({ page }) => {
  await setup(page); await page.goto("/?view=overview"); await opened(page);
  const trigger = page.getByRole("button", { name: /^Search pages/ }); await trigger.focus();
  await page.keyboard.press("Control+k");
  const dialog = page.getByRole("dialog", { name: "Find a page", exact: true }), input = dialog.getByRole("combobox");
  await expect(input).toBeFocused(); await expect(dialog.getByRole("option")).toHaveCount(43);
  await page.keyboard.press("ArrowDown"); await expect(input).toHaveAttribute("aria-activedescendant", "page-result-1");
  await page.keyboard.press("ArrowUp"); await expect(input).toHaveAttribute("aria-activedescendant", "page-result-0");
  await input.fill('<img src=x onerror="alert(1)">'); await expect(dialog.getByText("No matching pages. Try another name or purpose.")).toBeVisible();
  await expect(dialog.locator("img")).toHaveCount(0);
  await input.fill("Metric explorer"); await page.keyboard.press("Enter");
  await expect(dialog).toBeHidden(); await expect(page.locator("#page-title")).toHaveText("Metric explorer");
  await trigger.click(); await page.keyboard.press("Escape"); await expect(dialog).toBeHidden(); await expect(trigger).toBeFocused();
});

test("workspace, environment, outbox count and session identity reflect actual API scope", async ({ page }) => {
  await setup(page, { development: true, training_data: true }); await page.goto("/?view=overview"); await opened(page);
  await expect(page.locator(".environment")).toHaveText("Training data");
  await expect(page.locator(".snapshot-indicator")).toHaveText("Manual snapshot");
  const outbox = page.getByRole("button", { name: /^Open paging outbox/ });
  await expect(outbox).toHaveAttribute("title", "Paging outbox · 0 snapshot records (not unread)");
  await expect(outbox.locator(".outbox-count")).toHaveText("0");
  await page.getByRole("combobox", { name: "Workspace", exact: true }).selectOption("peer"); await opened(page);
  await expect(page.locator(".page-breadcrumb")).toContainText("Fixture peer");
  await page.getByLabel("Session details", { exact: true }).click();
  const session = page.locator(".session-panel"); await expect(session).toContainText("Fixture operator"); await expect(session).toContainText("Fixture peer"); await expect(session).toContainText("viewer"); await expect(session).toContainText("fixture-version"); await expect(session).toContainText("Manual snapshot"); await axe(page);
  await expect(session).not.toContainText("fixture-private-csrf"); await page.keyboard.press("Escape");
  await expect(session).toBeHidden();
  await outbox.click(); await expect(page.locator("#page-title")).toHaveText("Paging outbox"); await expect(page).toHaveURL(/view=notifications$/);
});

test("missing environment, missing count, offline state and read failure stay explicit", async ({ page }) => {
  await setup(page, { development: false, training_data: false });
  await page.route("**/api/v1/workspaces/core/snapshot", route => route.fulfill({ json: snapshot("core", {}) }));
  await page.goto("/?view=overview"); await opened(page);
  await expect(page.locator(".environment")).toHaveText("Environment unspecified");
  await expect(page.locator(".outbox-count")).toHaveCount(0);
  await page.evaluate(() => { Object.defineProperty(navigator, "onLine", { configurable: true, get: () => false }); window.dispatchEvent(new Event("offline")); });
  await expect(page.locator(".snapshot-indicator")).toHaveText("Browser offline");
  await page.evaluate(() => { Object.defineProperty(navigator, "onLine", { configurable: true, get: () => true }); window.dispatchEvent(new Event("online")); });
  await page.route("**/api/v1/workspaces/core/snapshot", route => route.fulfill({ status: 503, json: { message: "Fixture unavailable" } }));
  await page.locator(".head-actions").getByRole("button", { name: /Refresh/ }).click();
  await expect(page.locator(".snapshot-indicator")).toHaveText("Snapshot unavailable"); await expect(page.getByRole("alert")).toContainText("Fixture unavailable");
});

test("failed sign-out retains manual snapshot and requires a confirmed logout", async ({ page }) => {
  await setup(page); await page.route("**/auth/logout", route => route.fulfill({ status: 503, json: { message: "Fixture sign-out failure" } }));
  await page.goto("/?view=overview"); await opened(page); await page.getByRole("button", { name: "Sign out", exact: true }).click();
  await expect(page.getByRole("alert")).toContainText("Sign-out unconfirmed"); await expect(page.locator(".snapshot-indicator")).toHaveText("Manual snapshot");
  await expect(page.locator("#page-title")).toHaveText("Command center");
});

test("mobile navigation uses a modal focus trap and restores the opener", async ({ page }, testInfo) => {
  await setup(page); await page.setViewportSize({ width: 390, height: 844 }); await page.goto("/?view=overview");
  await expect(page.locator("#page-title")).toBeVisible();
  await expect(page.locator("#workspace-navigation")).toBeHidden();
  const mark = await page.locator(".shell-brand .brand-mark").boundingBox(), context = await page.locator(".workspace-context").boundingBox();
  expect(mark).not.toBeNull(); expect(context).not.toBeNull(); expect(context!.x).toBeGreaterThanOrEqual(mark!.x + mark!.width);
  const toggle = page.getByRole("button", { name: "Open navigation", exact: true }); await toggle.click();
  const dialog = page.getByRole("dialog", { name: "Workspace navigation", exact: true }); await expect(dialog).toBeVisible();
  for (let index = 0; index < 6; index++) { await page.keyboard.press("Tab"); expect(await page.evaluate(() => !!document.activeElement?.closest(".sidebar-dialog"))).toBe(true); }
  await page.keyboard.press("Control+k"); await expect(page.getByRole("dialog", { name: "Find a page" })).toBeHidden();
  await axe(page, ".sidebar-dialog");
  await page.screenshot({ path: testInfo.outputPath("mobile-navigation.png") });
  await page.keyboard.press("Escape"); await expect(dialog).toBeHidden(); await expect(toggle).toBeFocused();
  await toggle.click(); await navigation(page).getByRole("button", { name: "Alert queue", exact: true }).click();
  await expect(dialog).toBeHidden(); await expect(page.locator("#page-title")).toBeFocused();
  await expect(page.locator("#page-title")).toHaveText("Alert queue");
  await toggle.click(); await navigation(page).getByRole("button", { name: "Command center", exact: true }).click();
  await expect(dialog).toBeHidden();
  await page.getByRole("button", { name: /^Search pages/ }).click();
  await expect(page.getByRole("dialog", { name: "Find a page" })).toBeVisible(); await page.keyboard.press("Escape");
  await axe(page);
  await page.screenshot({ path: testInfo.outputPath("mobile-dark.png") });
  await page.getByLabel("Session details", { exact: true }).click(); await axe(page); await page.getByRole("button", { name: "Toggle theme", exact: true }).click();
  await page.keyboard.press("Escape"); await expect(page.locator("html")).toHaveClass(/theme-light/); await axe(page);
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
  await page.screenshot({ path: testInfo.outputPath("mobile-light.png") });
});

for (const [width, height] of [[1280, 800], [1440, 900], [1600, 1000], [1920, 1080]]) {
  test(`dark and light shell remain accessible at ${width}x${height}`, async ({ page }, testInfo) => {
    const remote: string[] = []; page.on("request", request => { if (!new URL(request.url()).hostname.match(/^(127\.0\.0\.1|localhost)$/)) remote.push(request.url()); });
    await setup(page); await page.setViewportSize({ width, height }); await page.goto("/?view=overview"); await opened(page);
    for (const theme of ["dark", "light"]) {
      if (theme === "light") await page.getByRole("button", { name: "Toggle theme", exact: true }).click();
      await page.evaluate(() => document.fonts.ready);
      expect(await page.evaluate(() => document.fonts.check('13px "Inter"'))).toBe(true);
      await expect(page.locator(".browser-clock")).toBeVisible();
      await axe(page);
      expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
      await page.screenshot({ path: testInfo.outputPath(`${theme}-${width}x${height}.png`) });
    }
    expect(remote).toEqual([]);
    await page.getByRole("button", { name: /^Search pages/ }).click(); await axe(page, ".page-finder");
    if (width === 1440) await page.screenshot({ path: testInfo.outputPath("page-finder.png") });
  });
}

test("reduced motion and browser-local clock remain independent of snapshot freshness", async ({ page }) => {
  await setup(page); await page.setViewportSize({ width: 1920, height: 1080 }); await page.emulateMedia({ reducedMotion: "reduce" });
  await page.goto("/?view=overview"); await opened(page);
  await expect(page.locator(".browser-clock")).toBeVisible(); await expect(page.locator(".browser-clock")).toHaveAttribute("title", /not a telemetry freshness/);
  await expect(page.locator(".head-actions")).toContainText("Snapshot");
  await expect(page.locator(".group-chevron").first()).toHaveCSS("transition-duration", "1e-05s");
});
