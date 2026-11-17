import { expect, test, type Page } from "@playwright/test";
import AxeBuilder from "@axe-core/playwright";

const workspace = "00000000-0000-0000-0000-000000000001";
const operator = {
  id: "00000000-0000-0000-0000-000000000010",
  name: "Operations Test",
  username: "operator@local",
  csrf_token: "fixture-csrf",
  workspaces: [{ id: workspace, name: "Operations and regional transport network", role: "lead", sites: null, state: "active" }],
};
const collections = [
  "asset_service_links", "monitoring_templates", "inventory_candidates", "assets", "services",
  "alerts", "incidents", "problems", "maintenance", "runbooks", "handovers", "connectors",
  "notifications", "policies", "oncall_schedules", "notification_routes",
];
const alert = {
  id: "00000000-0000-0000-0000-000000000101", version: 1,
  summary: "WAN uplink loss on the Tripoli distribution edge router",
  asset_name: "Edge router 2001:db8:85a3::8a2e:370:7334",
  site: "Tripoli regional distribution network", state: "firing", severity: "critical",
  acknowledged: false, owner: "", created_at: "2026-11-14T15:00:00Z", timeline: [],
};

async function installation(page: Page, view = "alerts") {
  const snapshot = {
    workspace_id: workspace, workspace_name: operator.workspaces[0].name,
    workspace_state: "active", workspace_version: 1,
    cursor: "00000000-0000-0000-0000-000000000020", server_time: new Date().toISOString(),
    training_data: false,
    counts: Object.fromEntries(collections.map((kind) => [kind, kind === "alerts" ? 1 : 0])),
    ...Object.fromEntries(collections.map((kind) => [kind, kind === "alerts" ? [alert] : []])),
  };
  await page.route("**/api/v1/**", (route) => {
    const path = new URL(route.request().url()).pathname;
    if (path.endsWith("/auth/config")) return route.fulfill({ json: { mode: "local", development: true, training_data: false, version: "0.1.0", login_url: "/auth/login" } });
    if (path.endsWith("/me")) return route.fulfill({ json: operator });
    if (path.endsWith("/snapshot")) return route.fulfill({ json: snapshot });
    if (path.endsWith("/stream")) return route.fulfill({ contentType: "text/event-stream", body: "event: ready\ndata: {}\n\n" });
    if (path.endsWith("/command-center")) return route.fulfill({ json: { workspace_id: workspace, workspace_state: "active", as_of: new Date().toISOString(), groups: {}, site_scope: null, recent_window_seconds: 900, impact_model: "test fixture", measurement_note: "Browser fixture" } });
    return route.fulfill({ json: { items: path.endsWith("/alerts") ? [alert] : [], next_cursor: "" } });
  });
  await page.goto(`/?workspace=${workspace}&view=${view}`);
  await expect(page.getByRole("heading", { name: view === "alerts" ? "Alert queue" : "Incidents", exact: true }).first()).toBeVisible();
  await page.evaluate(() => document.fonts.ready);
}

async function expectViewportContainsControls(page: Page) {
  const geometry = await page.locator(".topbar").evaluate((header) => ({
    viewport: innerWidth,
    document: document.documentElement.scrollWidth,
    outside: [...document.querySelectorAll("main *")].filter(el => el.getBoundingClientRect().right > innerWidth + 1).slice(0, 12).map(el => ({tag: el.tagName, cls: el.className, right: el.getBoundingClientRect().right, width: el.getBoundingClientRect().width, overflow: getComputedStyle(el).overflow, minWidth: getComputedStyle(el).minWidth})),
    controls: [...header.querySelectorAll("button")].map((button) => {
      const bounds = button.getBoundingClientRect();
      return { visible: bounds.width > 0 && bounds.height > 0, x: bounds.x, right: bounds.right, width: bounds.width, height: bounds.height };
    }),
  }));
  expect(geometry.document, JSON.stringify(geometry.outside)).toBeLessThanOrEqual(geometry.viewport + 1);
  for (const target of geometry.controls.filter((control) => control.visible)) {
    expect(target.x).toBeGreaterThanOrEqual(-1);
    expect(target.right).toBeLessThanOrEqual(geometry.viewport + 1);
    expect(target.width).toBeGreaterThanOrEqual(44);
    expect(target.height).toBeGreaterThanOrEqual(44);
  }
}

test("320px reflow keeps actions reachable and alert columns independently scrollable", async ({ page }) => {
  await page.setViewportSize({ width: 320, height: 720 });
  await installation(page);
  await expect(page.getByRole("table", { name: "Alert queue", exact: true })).toBeVisible();
  await expectViewportContainsControls(page);
  const refresh = await page.getByRole("button", { name: "Refresh", exact: true }).boundingBox();
  expect(refresh?.height).toBeGreaterThanOrEqual(44);
  const scroller = page.locator(".table-scroll").first();
  const dimensions = await scroller.evaluate((element) => ({ visible: element.clientWidth, content: element.scrollWidth }));
  expect(dimensions.content).toBeGreaterThan(dimensions.visible);
  // Keyboard users must be able to reach the overflow container itself.
  await expect(scroller).toHaveAttribute("tabindex", "0");
  await scroller.focus();
  await expect(scroller).toBeFocused();
  await page.keyboard.press("ArrowRight");
  await expect.poll(() => scroller.evaluate((element) => element.scrollLeft)).toBeGreaterThan(0);
  const accessibility = await new AxeBuilder({ page }).include(".topbar").analyze();
  expect(accessibility.violations).toEqual([]);
});

test("tablet RTL preserves sidebar bounds and 44px navigation targets", async ({ page }) => {
  await page.setViewportSize({ width: 900, height: 1000 });
  await installation(page);
  await page.getByRole("button", { name: /Switch layout direction/ }).click();
  await expect(page.locator(".app-shell")).toHaveAttribute("dir", "rtl");
  await expectViewportContainsControls(page);
  const bounds = await page.locator(".sidebar").boundingBox();
  expect(bounds?.x).toBeGreaterThanOrEqual(0);
  expect((bounds?.x ?? 0) + (bounds?.width ?? 0)).toBeLessThanOrEqual(900);
  for (const button of await page.locator(".sidebar .nav-item:visible").all()) {
    expect((await button.boundingBox())?.height).toBeGreaterThanOrEqual(44);
  }
  const select = await page.getByLabel("Operational workspace").boundingBox();
  expect(select?.height).toBeGreaterThanOrEqual(44);
});

test("small-screen creation dialog stays inside the viewport and restores keyboard focus", async ({ page }) => {
  await page.setViewportSize({ width: 320, height: 640 });
  await installation(page, "incidents");
  const trigger = page.getByRole("button", { name: "Create incident", exact: true });
  await trigger.click();
  const dialog = page.getByRole("dialog");
  await expect(dialog).toBeVisible();
  const bounds = await dialog.boundingBox();
  expect(bounds?.x).toBeGreaterThanOrEqual(0);
  expect(bounds?.y).toBeGreaterThanOrEqual(0);
  expect((bounds?.x ?? 0) + (bounds?.width ?? 0)).toBeLessThanOrEqual(320);
  expect((bounds?.y ?? 0) + (bounds?.height ?? 0)).toBeLessThanOrEqual(640);
  await expect.poll(() => dialog.evaluate((element) => element.contains(document.activeElement))).toBe(true);
  await page.keyboard.press("Escape");
  await expect(dialog).toHaveCount(0);
  await expect(trigger).toBeFocused();
});

test("reduced motion and forced colors retain an explicit keyboard focus indicator", async ({ page }) => {
  await page.emulateMedia({ reducedMotion: "reduce", forcedColors: "active" });
  await installation(page);
  const refresh = page.getByRole("button", { name: "Refresh", exact: true });
  // Drive keyboard navigation so the browser applies :focus-visible based on
  // real keyboard modality rather than script-driven element.focus().
  for (let tab = 0; tab < 40; tab++) {
    await page.keyboard.press("Tab");
    if (await refresh.evaluate((element) => element === document.activeElement)) break;
  }
  await expect(refresh).toBeFocused();
  const focus = await refresh.evaluate((element) => {
    const style = getComputedStyle(element);
    return { width: style.outlineWidth, style: style.outlineStyle, transition: style.transitionDuration };
  });
  expect(focus.width).toBe("3px");
  expect(focus.style).toBe("solid");
  expect(focus.transition).toBe("0s");
});
