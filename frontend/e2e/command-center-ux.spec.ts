import { mkdirSync, writeFileSync } from "node:fs";
import { expect, test } from "@playwright/test";
import AxeBuilder from "@axe-core/playwright";
import { commandUXFixture, workspace, otherWorkspace } from "./support/command-ux-fixture";
import { accountAction } from "./account-actions";

const directory = process.env.NOC_COMMAND_UX_DIR || "../artifacts/command-center-ux-20261120";
const baseline = process.env.NOC_COMMAND_BASELINE === "1";
mkdirSync(`${directory}/${baseline ? "before" : "after"}`, { recursive: true });

for (const [width, height] of [[1366, 768], [1600, 900], [1920, 1080], [1100, 768], [820, 1180]]) {
  test(`command operational geometry ${width}x${height}`, async ({ page }) => {
    await commandUXFixture(page); await page.setViewportSize({ width, height });
    await page.goto(`/?workspace=${workspace}&view=overview`);
    const table = page.getByRole("table", { name: "Alert queue", exact: true });
    await expect(table).toContainText("Fixture: core uplink unavailable");
    await page.evaluate(() => document.fonts.ready);
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth + 1)).toBe(true);
    await page.screenshot({ path: `${directory}/${baseline ? "before" : "after"}/populated-dark-${width}x${height}.png`, fullPage: true });
    await page.screenshot({ path: `${directory}/${baseline ? "before" : "after"}/viewport-dark-${width}x${height}.png` });
    const geometry = await table.locator("tbody tr").first().evaluate(el => ({ firstRowTop: el.getBoundingClientRect().top, firstRowBottom: el.getBoundingClientRect().bottom, viewport: { width: innerWidth, height: innerHeight }, documentWidth: document.documentElement.scrollWidth }));
    writeFileSync(`${directory}/${baseline ? "before" : "after"}/geometry-${width}.json`, JSON.stringify(geometry, null, 2));
    if (!baseline) {
      if (width >= 1100) expect(await table.locator("tbody tr").first().evaluate(el => el.getBoundingClientRect().bottom)).toBeLessThan(height);
      expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([]);
      await expect(page.locator(".command-count-line")).toContainText("12 active in scope");
      await expect(page.locator(".command-count-line")).toContainText("6 loaded on this page");
      await accountAction(page, /Switch theme/);
      expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([]);
      await page.screenshot({ path: `${directory}/after/populated-light-${width}x${height}.png`, fullPage: true });
      await page.screenshot({ path: `${directory}/after/viewport-light-${width}x${height}.png` });
    }
  });
}

test("active queue filters and pagination report scoped, matching and loaded counts", async ({ page }) => {
  test.skip(baseline, "Baseline captures only");
  const state = await commandUXFixture(page); await page.goto(`/?workspace=${workspace}&view=overview`);
  await expect.poll(() => state.queries.at(-1)?.searchParams.get("status")).toBe("firing");
  await page.getByRole("button", { name: "Next", exact: true }).click();
  await expect(page).toHaveURL(/cursor=q1.fixture_page2/);
  await expect(page.getByRole("table", { name: "Alert queue", exact: true })).toContainText("Fixture: infrastructure fault 12");
  await page.getByRole("button", { name: "Critical", exact: true }).click();
  await expect(page).not.toHaveURL(/cursor=/);
  await expect(page.locator(".command-count-line")).toContainText("Filtered matches: 2");
  await expect(page.locator(".command-count-line")).toContainText("2 loaded on this page");
  await page.getByLabel("Search operational records", { exact: true }).fill("no-such-fault");
  await expect(page.getByRole("heading", { name: "No matching records" })).toBeVisible();
  await expect(page.locator(".command-count-line")).toContainText("Filtered matches: 0");
  await expect(page.locator(".command-count-line")).toContainText("12 active in scope");
  await page.screenshot({ path: `${directory}/after/filtered-empty.png`, fullPage: true });
  await page.getByRole("button", { name: "Clear queue filters", exact: true }).click();
  await expect(page.getByRole("table", { name: "Alert queue", exact: true })).toContainText("Fixture: core uplink unavailable");
});

test("failed queue and nonzero-summary empty queue show reconciliation and recovery", async ({ page }) => {
  test.skip(baseline, "Baseline captures only");
  const state = await commandUXFixture(page); await page.goto(`/?workspace=${workspace}&view=overview`);
  await expect(page.getByRole("table", { name: "Alert queue", exact: true })).toBeVisible();
  state.queueError = true;
  await page.getByRole("button", { name: "Refresh", exact: true }).click();
  await expect(page.getByText("Alert queue read failed", { exact: true })).toBeVisible();
  await expect(page.locator(".command-priority-preview")).toContainText(["Fixture: core uplink unavailable", "Fixture: infrastructure fault 2", "Fixture: infrastructure fault 3"]);
  await expect(page.getByRole("heading", { name: "No matching records" })).toHaveCount(0);
  await page.screenshot({ path: `${directory}/after/queue-error.png`, fullPage: true });
  state.queueError = false; state.queueEmpty = true;
  await page.getByRole("button", { name: "Retry queue and summary", exact: true }).click();
  await expect(page.getByText("Queue and summary need reconciliation", { exact: true })).toBeVisible();
  await expect(page.getByRole("heading", { name: "No matching records" })).toHaveCount(0);
  state.queueEmpty = false;
  await page.getByRole("button", { name: "Retry queue and summary", exact: true }).click();
  await expect(page.getByRole("table", { name: "Alert queue", exact: true })).toBeVisible();
});

test("pending queue is busy and never presented as zero; manual refresh reissues page without cursor changes", async ({ page }) => {
  test.skip(baseline, "Baseline captures only");
  const state = await commandUXFixture(page); let release!: () => void;
  state.releaseQueue = new Promise<void>(resolve => { release = resolve; });
  await page.goto(`/?workspace=${workspace}&view=overview`);
  await expect(page.locator(".queue-panel")).toHaveAttribute("aria-busy", "true");
  await expect(page.getByText("Reading operational queue…", { exact: true })).toBeVisible();
  await expect(page.getByRole("heading", { name: "No matching records" })).toHaveCount(0);
  await page.screenshot({ path: `${directory}/after/queue-loading.png`, fullPage: true });
  release(); state.releaseQueue = null;
  await expect(page.getByRole("table", { name: "Alert queue", exact: true })).toBeVisible();
  const reads = state.queries.length;
  await page.getByRole("button", { name: "Refresh", exact: true }).click();
  await expect.poll(() => state.queries.length).toBeGreaterThan(reads);
});

test("live state follows stream events and scope switches clear the prior workspace", async ({ page }) => {
  test.skip(baseline, "Baseline captures only");
  const state = await commandUXFixture(page); await page.goto(`/?workspace=${workspace}&view=overview`);
  await expect(page.locator(".connection-state")).toContainText("Live updates");
  const reads = state.queries.length;
  await page.evaluate(() => (window as any).commandUXStreams.at(-1).emit("change"));
  await expect.poll(() => state.queries.length).toBeGreaterThan(reads);
  await page.evaluate(() => (window as any).commandUXStreams.at(-1).onerror?.());
  await expect(page.locator(".connection-state")).toContainText("Updates disconnected");
  await page.getByLabel("Operational workspace", { exact: true }).selectOption(otherWorkspace);
  await expect(page.locator(".command-count-line")).toContainText("0 active in scope");
  await expect(page.locator("main")).not.toContainText("Fixture: core uplink unavailable");
});

test("verified telemetry is explicit per host and stale, failed or foreign readings remain unknown", async ({ page }) => {
  test.skip(baseline, "Baseline captures only");
  const state = await commandUXFixture(page); await page.goto(`/?workspace=${workspace}&view=overview`);
  await page.getByLabel("Infrastructure collector", { exact: true }).selectOption({ label: "Fixture Linux host · Tripoli" });
  await expect(page.locator(".command-utilization dd:not(.command-utilization-detail)")).toHaveText(["20.0%", "64.0%", "85.0%", "—", "—"]);
  state.telemetryStale = true;
  await page.getByRole("button", { name: "Refresh readings", exact: true }).click();
  await expect(page.locator(".command-utilization dd:not(.command-utilization-detail)")).toHaveText(Array(5).fill("—"));
  await expect(page.locator(".command-utilization")).toContainText("Stale / unverified source");
  state.telemetryStale = false; state.telemetryForeign = true;
  await page.getByRole("button", { name: "Refresh readings", exact: true }).click();
  await expect(page.locator(".command-utilization")).toContainText("Metric scope or collector revision changed");
  state.telemetryForeign = false; state.telemetryError = true;
  await page.getByRole("button", { name: "Refresh readings", exact: true }).click();
  await expect(page.locator(".command-utilization")).toContainText("Fixture: metrics store unavailable");
});

test("viewer can investigate and cannot mutate response records", async ({ page }) => {
  test.skip(baseline, "Baseline captures only");
  await commandUXFixture(page, "viewer"); await page.goto(`/?workspace=${workspace}&view=overview`);
  await expect(page.getByRole("table", { name: "Alert queue", exact: true })).toBeVisible();
  await expect(page.getByRole("checkbox", { name: /Select/ })).toHaveCount(0);
  await page.getByRole("button", { name: "Open Fixture: core uplink unavailable", exact: true }).click();
  await expect(page.getByRole("complementary", { name: "Investigation panel", exact: true })).toBeVisible();
  await expect(page.getByRole("button", { name: /^Acknowledge|^Assign selected owner|^Validate & resolve/ })).toHaveCount(0);
});
