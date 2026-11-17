import { expect, test, type Page } from "@playwright/test";
import AxeBuilder from "@axe-core/playwright";

// All API responses below are explicitly scoped keyboard-regression fixtures.
const workspace = "00000000-0000-0000-0000-000000000001";
const recordID = "00000000-0000-0000-0000-000000000101";
const kinds = ["asset_service_links", "monitoring_templates", "inventory_candidates", "assets", "services", "alerts", "incidents", "problems", "maintenance", "runbooks", "handovers", "connectors", "notifications", "policies", "oncall_schedules", "notification_routes"];

async function installation(page: Page, kind: "assets" | "alerts", deepLink = false, coverage = false, address = "192.168.97.47") {
  let removed = false;
  let revision = 20;
  const record = { id: recordID, version: 1, name: "Keyboard fixture host", summary: "Keyboard fixture observation", type: "server", ip: address, asset_name: "Keyboard fixture host", site: "Fixture site", state: kind === "assets" ? "healthy" : "firing", severity: "major", created_at: "2026-11-17T00:00:00Z", timeline: [] };
  await page.route("**/api/v1/**", route => {
    const path = new URL(route.request().url()).pathname;
    if (path.endsWith("/auth/config")) return route.fulfill({ json: { mode: "local", development: true, training_data: false, version: "fixture", login_url: "/auth/login" } });
    if (path.endsWith("/me")) return route.fulfill({ json: { id: "00000000-0000-0000-0000-000000000010", name: "Keyboard fixture operator", username: "fixture@local", csrf_token: "fixture-only", workspaces: [{ id: workspace, name: "Keyboard fixture", role: "lead", sites: null, state: "active" }] } });
    if (path.endsWith("/snapshot")) return route.fulfill({ json: { workspace_id: workspace, workspace_name: "Keyboard fixture", workspace_state: "active", workspace_version: 1, cursor: `00000000-0000-0000-0000-${String(revision).padStart(12, "0")}`, server_time: "2026-11-17T00:00:00Z", training_data: false, counts: Object.fromEntries(kinds.map(collection => [collection, collection === kind && !removed ? 1 : 0])), ...Object.fromEntries(kinds.map(collection => [collection, collection === kind && !removed ? [record] : []])) } });
    if (path.endsWith("/stream")) return route.fulfill({ contentType: "text/event-stream", body: "event: ready\ndata: {}\n\n" });
    if (path.endsWith(`/${kind}/${recordID}`)) return route.fulfill({ json: record });
    if (coverage && path.endsWith(`/assets/${recordID}/coverage`)) return route.fulfill({ json: { as_of: "2026-11-17T00:00:00Z", status: "current", profile_name: "Explicit coverage fixture", profile_revision: 1, expected_checks: 2, current_checks: 2, detection_status: "active", gap_alarm_policy: { enabled: false }, alarm_checks: [], checks: ["telegraf:heartbeat", "telegraf:samples"].map(key => ({ key, coverage_state: "current", max_age_seconds: 180, sampled_at: "2026-11-17T00:00:00Z", observed_at: "2026-11-17T00:00:01Z" })) } });
    if (path.endsWith(`/${kind}`)) return route.fulfill({ json: { items: removed ? [] : [record], next_cursor: "" } });
    return route.fulfill({ status: 403, json: { message: "Outside the keyboard fixture scope" } });
  });
  await page.goto(`/?workspace=${workspace}&view=${kind}${deepLink ? `&record=${recordID}` : ""}`);
  await expect(page.locator(".table-scroll .record-link")).toBeVisible();
  return { remove: () => { removed = true; revision++; } };
}

for (const kind of ["assets", "alerts"] as const) {
  for (const exit of ["close", "Escape"] as const) {
    test(`investigation keyboard ${kind} ${exit} restores the opening row control`, async ({ page }) => {
      await installation(page, kind);
      const opener = page.locator(".table-scroll .record-link");
      await opener.focus();
      await page.keyboard.press("Enter");
      const close = page.getByRole("button", { name: "Close investigation", exact: true });
      await expect(close).toBeVisible();
      await close.focus();
      await page.keyboard.press(exit === "close" ? "Enter" : "Escape");
      await expect(page.locator(".detail-content")).toHaveCount(0);
      await expect(opener).toBeFocused();
      await expect.poll(() => new URL(page.url()).searchParams.has("record")).toBe(false);
    });
  }
}

test("investigation keyboard removed opener falls back to the current search control", async ({ page }) => {
  const fixture = await installation(page, "assets");
  await page.locator(".table-scroll .record-link").focus();
  await page.keyboard.press("Enter");
  await expect(page.locator(".detail-content")).toBeVisible();
  fixture.remove();
  await page.getByRole("button", { name: "Refresh", exact: true }).click();
  await expect(page.locator(".table-scroll .record-link")).toHaveCount(0);
  const close = page.getByRole("button", { name: "Close investigation", exact: true });
  await close.focus();
  await page.keyboard.press("Enter");
  await expect(page.locator(".detail-content")).toHaveCount(0);
  await expect(page.getByLabel("Search operational records", { exact: true })).toBeFocused();
});

test("investigation keyboard deep link Escape falls back to the named current table", async ({ page }) => {
  await installation(page, "assets", true);
  const close = page.getByRole("button", { name: "Close investigation", exact: true });
  await close.focus();
  await page.keyboard.press("Escape");
  await expect(page.locator(".detail-content")).toHaveCount(0);
  await expect(page.getByRole("region", { name: "assets records · scroll to view all columns", exact: true })).toBeFocused();
});

test("populated monitoring coverage remains readable in both themes and directions at enlarged text", async ({ page }) => {
  await page.setViewportSize({ width: 1366, height: 768 });
  await installation(page, "assets", false, true);
  await page.locator(".table-scroll .record-link").press("Enter");
  await expect(page.locator(".coverage-total")).toContainText("2 / 2");
  await page.evaluate(() => document.documentElement.style.fontSize = "32px");
  for (const direction of ["ltr", "rtl"]) for (const theme of ["dark", "light"]) {
    if (await page.locator(".app-shell").getAttribute("dir") !== direction) await page.getByRole("button", { name: /Switch layout direction/ }).click();
    if (!(await page.locator(".app-shell").getAttribute("class"))!.includes(`theme-${theme}`)) await page.getByRole("button", { name: /Switch theme/ }).click();
    await page.waitForTimeout(250);
    const address = page.getByRole("region", { name: "Management address · scroll to read", exact: true });
    const addressGeometry = await address.evaluate(node => {
      const text = node.querySelector("bdi")!, range = document.createRange(); range.selectNodeContents(text);
      const bounds = text.getBoundingClientRect(), container = node.getBoundingClientRect();
      return { rects: range.getClientRects().length, fits: bounds.left >= container.left - 1 && bounds.right <= container.right + 1, nowrap: getComputedStyle(text).whiteSpace };
    });
    expect(addressGeometry).toEqual({ rects: 1, fits: true, nowrap: "nowrap" });
    const evidence = page.getByRole("button", { name: "Refresh evidence", exact: true });
    const action = await evidence.evaluate(node => {
      const bounds = node.getBoundingClientRect(), panel = node.closest(".coverage-panel")!.getBoundingClientRect();
      return { contained: bounds.left >= panel.left - 1 && bounds.right <= panel.right + 1, fullLabel: node.scrollWidth <= node.clientWidth + 1 };
    });
    expect(action).toEqual({ contained: true, fullLabel: true });
    const result = await new AxeBuilder({ page }).include(".coverage-panel").analyze();
    expect(result.violations).toEqual([]);
  }
});


test("management address preserves an entire IPv6 identifier in a named keyboard scrolling region", async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await page.addInitScript(() => document.addEventListener("DOMContentLoaded", () => document.documentElement.style.fontSize = "32px"));
  const ip = "2001:0db8:85a3:0000:0000:8a2e:0370:7334";
  await installation(page, "assets", true, false, ip);
  const address = page.getByRole("region", { name: "Management address · scroll to read", exact: true });
  await expect(address).toHaveText(ip);
  const shape = await address.evaluate(node => { const range = document.createRange(); range.selectNodeContents(node.querySelector("bdi")!); return { lines: range.getClientRects().length, scrolls: node.scrollWidth > node.clientWidth }; });
  expect(shape).toEqual({ lines: 1, scrolls: true });
  await address.focus(); await expect(address).toBeFocused(); await address.press("ArrowRight");
  await expect.poll(() => address.evaluate(node => node.scrollLeft)).toBeGreaterThan(0);
});
