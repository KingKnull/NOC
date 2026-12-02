import { test, expect, type Page } from "@playwright/test";
import AxeBuilder from "@axe-core/playwright";
import { setupAlerts } from "./fixtures/alerts";

async function ready(page: Page) {
  await expect(page.getByRole("heading", { name: "2 alert records on this server page", exact: true })).toBeVisible();
  await expect(page.getByText("Fixture router alert 1", { exact: true })).toBeVisible();
}
async function axe(page: Page) {
  const result = await new AxeBuilder({ page }).include(".alert-queue-workspace").withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"]).analyze();
  expect(result.violations).toEqual([]);
}

test("alert queue follows server cursors, clears page selection and binds every filter to the next cursor", async ({ page }) => {
  const state = await setupAlerts(page);
  await page.goto("/?view=alerts"); await ready(page);
  expect(state.requests[0].params).toEqual({ limit: "50", sort: "priority" });
  await page.getByRole("checkbox", { name: "Select Fixture router alert 1", exact: true }).check();
  await page.getByRole("button", { name: "Next page", exact: true }).click();
  await expect(page.getByText("Fixture router alert 3", { exact: true })).toBeVisible();
  await expect(page.getByText("0 selected · maximum50 per triage request", { exact: true })).toBeVisible();
  expect(state.requests[1]).toMatchObject({ cursor: "q1.cGFnZTI", params: { limit: "50", sort: "priority", cursor: "q1.cGFnZTI" } });
  await page.getByRole("button", { name: "Previous page", exact: true }).click(); await ready(page);

  await page.getByRole("textbox", { name: "Search metadata", exact: true }).fill("router core");
  await page.getByRole("combobox", { name: "State", exact: true }).selectOption("firing");
  await page.getByRole("combobox", { name: "Severity", exact: true }).selectOption("major");
  await page.getByRole("combobox", { name: "Site", exact: true }).selectOption("Benghazi");
  await page.getByRole("combobox", { name: "Acknowledged", exact: true }).selectOption("false");
  await page.getByRole("combobox", { name: "Source group", exact: true }).selectOption("metric_coverage");
  await page.getByRole("combobox", { name: "Queue order", exact: true }).selectOption("deadline");
  await page.getByRole("button", { name: "Apply filters", exact: true }).click();
  await expect(page.getByText("Fixture router alert 2", { exact: true })).toBeVisible();
  const filtered = state.requests.at(-1)!;
  expect(filtered.params).toEqual({ limit: "50", sort: "deadline", q: "router core", status: "firing", severity: "major", site: "Benghazi", acknowledged: "false", group: "metric_coverage" });
  await page.getByRole("button", { name: "Next page", exact: true }).click();
  expect(state.requests.at(-1)?.params).toMatchObject({ cursor: "q1.cGFnZTI", q: "router core", site: "Benghazi", severity: "major", sort: "deadline" });
  await expect(page.getByText("Fixture router alert 3", { exact: true })).toBeVisible();
});

test("malformed queue data remains an error and viewers cannot triage", async ({ page }) => {
  await setupAlerts(page, { malformed: true }); await page.goto("/?view=alerts");
  await expect(page.getByRole("alert")).toContainText("alert page is incomplete");
  await expect(page.getByText("No alert records returned for these filters", { exact: true })).toHaveCount(0);

  await setupAlerts(page, { role: "viewer" }); await page.goto("/?view=alerts"); await ready(page);
  await expect(page.getByRole("button", { name: "Apply to selected", exact: true })).toHaveCount(0);
  await expect(page.getByRole("checkbox", { name: "Select Fixture router alert 1", exact: true })).toHaveCount(0);
});

test("alert queue fits desktop and mobile viewports with a keyboard-scrollable high-volume table", async ({ page }, testInfo) => {
  await setupAlerts(page); await page.goto("/?view=alerts"); await ready(page); await axe(page);
  for (const [width, height] of [[1280, 800], [1440, 900], [1600, 1000], [1920, 1080]]) {
    await page.setViewportSize({ width, height });
    await expect.poll(() => page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
    await page.screenshot({ path: testInfo.outputPath(`alerts-${width}x${height}.png`) });
  }
  await page.setViewportSize({ width: 390, height: 844 });
  await expect.poll(() => page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
  const table = page.getByRole("region", { name: "Scrollable alert queue table", exact: true });
  await table.focus(); await page.keyboard.press("End"); await axe(page);
  await page.screenshot({ path: testInfo.outputPath("alerts-mobile.png") });
});
