import { expect, test } from "@playwright/test";
import AxeBuilder from "@axe-core/playwright";
import { mkdirSync, writeFileSync } from "node:fs";
import { navigation } from "../src/navigation";
import { commandUXFixture, workspace } from "./support/command-ux-fixture";

const evidence = "../artifacts/platform-design-20261120";
const baseline = process.env.NOC_DESIGN_BASELINE === "1";
const representative = ["overview", "alerts", "assets", "logs", "network", "metrics"];

// Explicit browser fixtures exercise presentation only. No operational backend
// or persisted records are changed by this audit.
for (const theme of ["dark", "light"] as const) {
  test(`route inventory and visual audit · ${theme}`, async ({ page }) => {
    test.setTimeout(180_000);
    await page.setViewportSize({ width: 1600, height: 1000 });
    const state = await commandUXFixture(page, "admin");
    state.snapshotRows.alerts = state.alerts;
    await page.addInitScript(theme => localStorage.setItem("aether-atlas:theme", theme), theme);
    // Unrestricted admin is needed to inspect retention; it does not grant any
    // real authority because requests are intercepted in this isolated browser.
    await page.route("**/api/v1/me", route => route.fulfill({ json: {
      id: "fixture-admin", name: "Fixture operator", csrf_token: "fixture-only",
      workspaces: [{ id: workspace, name: "Fixture operational workspace", state: "active", role: "admin", sites: [] }],
    } }));
    const errors: string[] = [];
    page.on("pageerror", error => errors.push(error.message));
    const report: unknown[] = [];
    mkdirSync(evidence, { recursive: true });
    for (const destination of navigation) {
      await page.goto(`/?workspace=${workspace}&view=${destination.id}`);
      await expect(page.getByRole("heading", { name: destination.label, exact: true }).first()).toBeVisible();
      await page.waitForLoadState("networkidle");
      await page.evaluate(() => document.fonts.ready);
      const geometry = await page.evaluate(() => ({ viewport: innerWidth, document: document.documentElement.scrollWidth, heading: document.querySelector("h1")?.getBoundingClientRect().toJSON() }));
      report.push({ view: destination.id, theme, geometry, errors: [...errors] });
      expect(errors, destination.id).toEqual([]);
      await expect(page.getByText("could not render", { exact: false })).toHaveCount(0);
      if (!baseline) expect(geometry.document, destination.id).toBeLessThanOrEqual(geometry.viewport + 1);
      if (representative.includes(destination.id)) {
        await page.screenshot({ path: `${evidence}/${baseline ? "before" : "after"}-${theme}-${destination.id}.png` });
      }
    }
    writeFileSync(`${evidence}/${baseline ? "before" : "after"}-${theme}-routes.json`, JSON.stringify(report, null, 2) + "\n");
  });
}

test("shell navigation, identity and column controls support the keyboard", async ({ page }) => {
  test.skip(baseline, "Implementation acceptance follows the baseline capture.");
  await commandUXFixture(page);
  await page.goto(`/?workspace=${workspace}&view=alerts`);
  const siblings = page.getByRole("navigation", { name: "Operations views" });
  await expect(siblings).toBeVisible();
  await expect(siblings.getByRole("button", { name: "Alert queue", exact: true })).toHaveAttribute("aria-current", "page");
  await page.getByRole("button", { name: "Columns", exact: true }).click();
  const scope = page.getByRole("checkbox", { name: "Scope / context", exact: true });
  await scope.uncheck();
  await expect(page.getByRole("columnheader", { name: "Scope / context", exact: true })).toHaveCount(0);
  await page.keyboard.press("Escape");
  await page.reload();
  await expect(page.getByRole("columnheader", { name: "Scope / context", exact: true })).toHaveCount(0);
  await page.getByRole("button", { name: "Columns", exact: true }).click();
  await page.getByRole("button", { name: "Reset columns" }).click();
  await page.keyboard.press("Escape");
  const resize = page.getByRole("separator", { name: "Resize Signal / observation" });
  await resize.focus();
  const start = Number(await resize.getAttribute("aria-valuenow"));
  await page.keyboard.press("ArrowRight");
  await expect(resize).toHaveAttribute("aria-valuenow", String(start + 20));
  const results = await new AxeBuilder({ page }).include(".topbar").include(".resource-table").include(".mode-tab-strip").analyze();
  expect(results.violations).toEqual([]);
});

for (const [width, height] of [[1280, 800], [1440, 900], [1920, 1080], [2560, 1080], [768, 1024], [390, 844], [320, 640]]) {
  test(`operational layout · ${width}x${height}`, async ({ page }) => {
    test.skip(baseline, "Implementation acceptance follows the baseline capture.");
    test.setTimeout(90_000);
    await commandUXFixture(page);
    await page.setViewportSize({ width, height });
    for (const view of representative) {
      await page.goto(`/?workspace=${workspace}&view=${view}`);
      await expect(page.locator("h1")).toBeVisible();
      await page.waitForLoadState("networkidle");
      expect(await page.evaluate(() => document.documentElement.scrollWidth), view).toBeLessThanOrEqual(width + 1);
    }
    if (width < 720) {
      await page.getByRole("button", { name: "Open navigation", exact: true }).click();
      await expect(page.getByRole("button", { name: "Close navigation", exact: true }).first()).toBeVisible();
      await page.keyboard.press("Escape");
      await expect(page.getByRole("button", { name: "Open navigation", exact: true })).toBeFocused();
    }
  });
}
